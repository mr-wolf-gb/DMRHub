/*
 * OpenDMR - Open Source DMR (AMBE+2) Vocoder Library
 *
 * Implementation file
 */

#include "opendmr.h"
#include <cstring>
#include <cstdlib>
#include <cmath>
#include <new>

/* mbelib-neo for decoding */
extern "C" {
#include "mbelib.h"
}

/* MBEEncoder for encoding */
#include "mbeenc.h"

/*
 * ============================================================================
 * Version
 * ============================================================================
 */

#define OPENDMR_VERSION_MAJOR   1
#define OPENDMR_VERSION_MINOR   0
#define OPENDMR_VERSION_PATCH   0

static const char *version_string = "1.0.0";

/*
 * ============================================================================
 * Internal Constants
 * ============================================================================
 */

/* Golay FEC processing */
#include "cgolay24128.h"

/*
 * ============================================================================
 * Decoder Implementation
 * ============================================================================
 */

struct opendmr_decoder {
    mbe_parms cur_mp;
    mbe_parms prev_mp;
    mbe_parms prev_mp_enhanced;
};

opendmr_decoder_t *opendmr_decoder_create(void)
{
    opendmr_decoder_t *dec = static_cast<opendmr_decoder_t *>(calloc(1, sizeof(opendmr_decoder_t)));
    if (dec) {
        mbe_initMbeParms(&dec->cur_mp, &dec->prev_mp, &dec->prev_mp_enhanced);
    }
    return dec;
}

void opendmr_decoder_destroy(opendmr_decoder_t *dec)
{
    free(dec);
}

void opendmr_decoder_reset(opendmr_decoder_t *dec)
{
    if (dec) {
        mbe_initMbeParms(&dec->cur_mp, &dec->prev_mp, &dec->prev_mp_enhanced);
    }
}

/*
 * Compute PRNG mask for B-block descrambling.
 * Uses the same algorithm as mbelib's mbe_demodulateAmbe3600Data_common.
 */
static uint32_t compute_prng_mask_23bit(uint32_t aOrig)
{
    uint16_t pr[24];
    pr[0] = static_cast<uint16_t>(16U * aOrig);

    for (int i = 1; i < 24; i++) {
        pr[i] = static_cast<uint16_t>((173U * static_cast<uint32_t>(pr[i - 1]) + 13849U) % 65536U);
    }

    for (int i = 1; i < 24; i++) {
        pr[i] = pr[i] / 32768U;
    }

    uint32_t mask = 0;
    for (int i = 1; i <= 23; i++) {
        if (pr[i])
            mask |= (1U << (23 - i));
    }
    return mask;
}

/*
 * Decode 72-bit AMBE+2 frame to 49-bit voice parameters.
 *
 * Frame format (DVSI/canonical order):
 *   - Bits 0-23:  A block (Golay 24,12 protected)
 *   - Bits 24-46: B block (Golay 23,12 + PRNG scrambled)
 *   - Bits 47-71: C block (raw: 11-bit C2 + 14-bit C3)
 *
 * Output format (mbelib ambe_d):
 *   - ambe_d[0-11]:  C0 data (12 bits from A)
 *   - ambe_d[12-23]: C1 data (12 bits from B)
 *   - ambe_d[24-34]: C2 data (11 bits)
 *   - ambe_d[35-48]: C3 data (14 bits)
 */
static void decode_ambe_frame(const uint8_t *frame72, char ambe_d[49])
{
    /* Extract A block - bits 0-23 */
    uint32_t a = 0;
    for (int i = 0; i < 24; i++) {
        int byte_idx = i / 8;
        int bit_pos = 7 - (i % 8);
        if ((frame72[byte_idx] >> bit_pos) & 1)
            a |= (0x800000U >> i);
    }

    /* Extract B block - bits 24-46 */
    uint32_t b = 0;
    for (int i = 0; i < 23; i++) {
        int pos = 24 + i;
        int byte_idx = pos / 8;
        int bit_pos = 7 - (pos % 8);
        if ((frame72[byte_idx] >> bit_pos) & 1)
            b |= (0x400000U >> i);
    }

    /* Extract C block - bits 47-71 */
    uint32_t c = 0;
    for (int i = 0; i < 25; i++) {
        int pos = 47 + i;
        int byte_idx = pos / 8;
        int bit_pos = 7 - (pos % 8);
        if ((frame72[byte_idx] >> bit_pos) & 1)
            c |= (0x1000000U >> i);
    }

    /* Golay decode A to get 12-bit C0 data */
    uint32_t aOrig = CGolay24128::decode24128(a);

    /* Descramble B with PRNG, then Golay decode to get 12-bit C1 data */
    uint32_t prng_mask = compute_prng_mask_23bit(aOrig);
    uint32_t b_descrambled = b ^ prng_mask;
    uint32_t bOrig = CGolay24128::decode23127(b_descrambled);

    /* Populate ambe_d in mbelib format */
    memset(ambe_d, 0, 49);

    /* ambe_d[0-11] = C0 data (aOrig, MSB first) */
    for (int i = 0; i < 12; i++)
        ambe_d[i] = (aOrig >> (11 - i)) & 1;

    /* ambe_d[12-23] = C1 data (bOrig, MSB first) */
    for (int i = 0; i < 12; i++)
        ambe_d[12 + i] = (bOrig >> (11 - i)) & 1;

    /* ambe_d[24-48] = C2 + C3 (from c, MSB first) */
    for (int i = 0; i < 25; i++)
        ambe_d[24 + i] = (c >> (24 - i)) & 1;
}

bool opendmr_decode(opendmr_decoder_t *dec,
                    const uint8_t ambe[OPENDMR_AMBE_FRAME_BYTES],
                    int16_t pcm[OPENDMR_PCM_SAMPLES],
                    int *errs)
{
    if (!dec || !ambe || !pcm)
        return false;

    /* DMRHub's dvsi client sends the 72-bit interleaved slot that dmrgo's
     * ambe.Encode makes (the MMDVMHost CAMBEFEC layout), not the 49 raw bits.
     * Invert columns(), Golay-decode sections A and B, descramble B with the
     * mask derived from A, and rebuild the 7-byte AMBE frame. */
    uint32_t c0 = 0, c1 = 0, c2 = 0, c3 = 0;
    for (int i = 0; i < 9; i++) {
        uint32_t x = ambe[i];
        c0 = (c0 << 2) | ((x >> 6 & 2) | (x >> 3 & 1));
        c1 = (c1 << 2) | ((x >> 5 & 2) | (x >> 2 & 1));
        c2 = (c2 << 2) | ((x >> 4 & 2) | (x >> 1 & 1));
        c3 = (c3 << 2) | ((x >> 3 & 2) | (x & 1));
    }
    uint32_t a = CGolay24128::decode24128((c0 << 6) | (c1 >> 12));
    uint32_t mask = 0;
    {
        uint32_t x = a << 4;
        for (int i = 0; i < 23; i++) {
            x = x * 0xAD + 0x3619;
            mask = (mask << 1) | ((x >> 15) & 1);
        }
    }
    uint32_t b = CGolay24128::decode23127((((c1 & 0xFFF) << 11) | (c2 >> 7)) ^ mask);
    uint32_t c = ((c2 & 0x7F) << 18) | c3;
    uint64_t v = ((uint64_t)a << 37) | ((uint64_t)b << 25) | c;
    uint8_t ambe7[7];
    for (int i = 0; i < 6; i++)
        ambe7[i] = (uint8_t)((v >> (41 - 8 * i)) & 0xFF);
    ambe7[6] = (uint8_t)((v & 1) << 7);

    char ambe_d[49];
    for (int i = 0; i < 49; i++)
        ambe_d[i] = (char)((ambe7[i / 8] >> (7 - (i % 8))) & 1);

    int err_count = 0;
    int err_count2 = 0;
    char err_str[64] = {0};

    mbe_processAmbe2450Data(pcm, &err_count, &err_count2, err_str,
                            ambe_d, &dec->cur_mp, &dec->prev_mp,
                            &dec->prev_mp_enhanced, 3);

    if (errs)
        *errs = err_count;

    return true;
}

/*
 * ============================================================================
 * Encoder Implementation
 * ============================================================================
 */

struct opendmr_encoder {
    MBEEncoder *enc;
    int gain_db;
};

opendmr_encoder_t *opendmr_encoder_create(void)
{
    opendmr_encoder_t *enc = static_cast<opendmr_encoder_t *>(calloc(1, sizeof(opendmr_encoder_t)));
    if (enc) {
        enc->enc = new (std::nothrow) MBEEncoder();
        if (!enc->enc) {
            /* Allocation failed - clean up and return NULL */
            free(enc);
            return nullptr;
        }
        enc->enc->set_dmr_mode();   /* AMBE+2 mode */
        enc->enc->set_gain_adjust(1.0f);
        enc->gain_db = 0;
    }
    return enc;
}

void opendmr_encoder_destroy(opendmr_encoder_t *enc)
{
    if (enc) {
        delete enc->enc;
        free(enc);
    }
}

void opendmr_encoder_reset(opendmr_encoder_t *enc)
{
    if (enc && enc->enc) {
        /* Re-create encoder to reset state */
        delete enc->enc;
        enc->enc = new (std::nothrow) MBEEncoder();
        if (!enc->enc) {
            /* Allocation failed - encoder is now in invalid state */
            return;
        }
        enc->enc->set_dmr_mode();
        enc->enc->set_gain_adjust(powf(10.0f, enc->gain_db / 20.0f));
    }
}

void opendmr_encoder_set_gain(opendmr_encoder_t *enc, int gain_db)
{
    if (enc && enc->enc) {
        /* Clamp to reasonable range */
        if (gain_db < -20) gain_db = -20;
        if (gain_db > 20) gain_db = 20;
        enc->gain_db = gain_db;
        enc->enc->set_gain_adjust(powf(10.0f, gain_db / 20.0f));
    }
}

/*
 * Pack the nine AMBE+2 voice parameters into the 49 information bits of a
 * DMR vocoder frame, left-aligned in the 72-bit buffer. The low 7 bits of the
 * last byte stay clear, as vocoder.AMBEFrame requires.
 *
 * Input: b[9] voice parameters from MBEEncoder
 * Output: the 49 information bits, most significant first, in frame72[0..48]
 */
static void encode_ambe_info(const int b[9], uint8_t *frame72)
{
    static const int b_lengths[9] = {7, 5, 5, 9, 7, 5, 4, 4, 3};
    memset(frame72, 0, 9);
    int pos = 0;
    for (int i = 0; i < 9; i++) {
        int val = b[i];
        for (int j = b_lengths[i] - 1; j >= 0; j--) {
            int bit = (val >> j) & 1;
            frame72[pos / 8] |= (uint8_t)(bit << (7 - (pos % 8)));
            pos++;
        }
    }
}

/*
 * Apply the AMBE+2 frame FEC of a DMR vocoder slot to the 49 information
 * bits, as dmrgo's vocoder.EncodeAMBE72 and ambe.Encode do: Golay(24,12) on
 * the first 12 bits, PN-scrambled Golay(23,12) on the next 12, the last 25
 * bits unprotected, interleaved into the slot. DMRHub puts the 72-bit result
 * straight on air, so the encoder must produce this slot; raw information
 * bits are not a valid on-air vocoder frame.
 */
static void apply_dmr_fec(const uint8_t info[9], uint8_t slot[9])
{
    uint64_t v = 0;
    for (int i = 0; i < 49; i++)
        v = (v << 1) | ((info[i >> 3] >> (7 - (i & 7))) & 1);

    uint32_t a = (uint32_t)((v >> 37) & 0xFFF);
    uint32_t b = (uint32_t)((v >> 25) & 0xFFF);
    uint32_t c = (uint32_t)(v & 0x1FFFFFF);

    uint32_t codeA = CGolay24128::encode24128(a) & 0xFFFFFF;

    /* The B block is scrambled with the 173/13849 LFSR seeded by a, the
     * sequence dmrgo's ambe.scramble and mbelib's demodulator use. */
    uint32_t mask = 0;
    uint32_t x = a << 4;
    for (int i = 0; i < 23; i++) {
        x = (x * 0xADu + 0x3619u) & 0xFFFFu;
        mask = (mask << 1) | ((x >> 15) & 1);
    }
    uint32_t codeB = ((CGolay24128::encode23127(b) >> 1) ^ mask) & 0x7FFFFF;

    uint32_t c0 = (codeA >> 6) & 0x3FFFF;
    uint32_t c1 = (((codeA & 0x3F) << 12) | (codeB >> 11)) & 0x3FFFF;
    uint32_t c2 = (((codeB & 0x7FF) << 7) | (c >> 18)) & 0x3FFFF;
    uint32_t c3 = c & 0x3FFFF;

    memset(slot, 0, 9);
    for (int i = 0; i < 9; i++) {
        int sh = 16 - 2 * i;
        uint8_t y = 0;
        y |= (uint8_t)(((c0 >> (sh + 1)) & 1) << 7);
        y |= (uint8_t)(((c1 >> (sh + 1)) & 1) << 6);
        y |= (uint8_t)(((c2 >> (sh + 1)) & 1) << 5);
        y |= (uint8_t)(((c3 >> (sh + 1)) & 1) << 4);
        y |= (uint8_t)(((c0 >> sh) & 1) << 3);
        y |= (uint8_t)(((c1 >> sh) & 1) << 2);
        y |= (uint8_t)(((c2 >> sh) & 1) << 1);
        y |= (uint8_t)((c3 >> sh) & 1);
        slot[i] = y;
    }
}

bool opendmr_encode(opendmr_encoder_t *enc,
                    const int16_t pcm[OPENDMR_PCM_SAMPLES],
                    uint8_t ambe[OPENDMR_AMBE_FRAME_BYTES])
{
    if (!enc || !enc->enc || !pcm || !ambe)
        return false;

    /* Encode PCM to voice parameters */
    int b[9] = {0};
    enc->enc->encode_dmr_params(pcm, b);

    /* Pack the parameters and apply the AMBE+2 frame FEC. DMRHub writes the
     * returned 72-bit slot to the air as-is, so it must not be raw bits. */
    uint8_t info[9];
    encode_ambe_info(b, info);
    apply_dmr_fec(info, ambe);

    return true;
}

/*
 * ============================================================================
 * Utility Functions
 * ============================================================================
 */

const char *opendmr_version(void)
{
    return version_string;
}

void opendmr_convert_frame(uint8_t bytes[OPENDMR_AMBE_FRAME_BYTES],
                           uint8_t bits[OPENDMR_AMBE_FRAME_BITS],
                           bool to_bits)
{
    if (to_bits) {
        /* bytes -> bits */
        for (int i = 0; i < 72; i++) {
            int byte_idx = i / 8;
            int bit_pos = 7 - (i % 8);
            bits[i] = (bytes[byte_idx] >> bit_pos) & 1;
        }
    } else {
        /* bits -> bytes */
        memset(bytes, 0, 9);
        for (int i = 0; i < 72; i++) {
            int byte_idx = i / 8;
            int bit_pos = 7 - (i % 8);
            if (bits[i])
                bytes[byte_idx] |= (1 << bit_pos);
        }
    }
}
