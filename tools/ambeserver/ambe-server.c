/*
 * ambe-server.c - AMBEserver packet protocol over UDP for DMRHub
 *
 * Speaks the DVSI AMBE-3000R packet protocol (chapter 6 of the AMBE-3000R
 * Vocoder Chip User's Manual v2.5) as an AMBEserver: one packet per UDP
 * datagram, channel packets decode 72-bit AMBE+2 frames to PCM and speech
 * packets encode PCM to 72-bit AMBE+2 frames.
 *
 * The vocoder is the software AMBE+2 codec of OpenDMR (decoder from
 * mbelib-neo, encoder from OP25). It is built as a separate program and
 * reached over a loopback UDP socket, so it is not linked into DMRHub. Its
 * source and GPL-2.0 licence are vendored under third_party/opendmr; see
 * third_party/opendmr/README.onpc.md. GPL-2.0 and patent terms apply to this
 * separate program.
 *
 * Usage: ambeserver [-b BIND] [-p PORT] [-c CHANNELS] [-v]
 */

#define _GNU_SOURCE

#include <arpa/inet.h>
#include <errno.h>
#include <signal.h>
#include <stdarg.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/types.h>
#include <time.h>
#include <unistd.h>

#include "opendmr.h"

#define START_BYTE   0x61
#define FIELD_PARITY 0x2F
#define MAX_LENGTH   384
#define HEADER_LEN   4
#define MAX_PACKET   (HEADER_LEN + MAX_LENGTH)
#define MAX_CHANNELS 3
#define FRAME_BYTES  OPENDMR_AMBE_FRAME_BYTES
#define FRAME_BITS   72
#define FRAME_SAMPLES OPENDMR_PCM_SAMPLES

/* Packet types (AMBE-3000R manual Table 29). */
enum {
	TYPE_CONTROL = 0x00,
	TYPE_CHANNEL = 0x01,
	TYPE_SPEECH  = 0x02,
};

/* Field identifiers (AMBE-3000R manual Table 31). */
enum {
	FIELD_SPEECH_DATA   = 0x00,
	FIELD_CHANNEL_DATA  = 0x01,
	FIELD_CMODE         = 0x02,
	FIELD_RATE_P        = 0x0A,
	FIELD_INIT          = 0x0B,
	FIELD_DCMODE        = 0x06,
	FIELD_SPEECH_FORMAT = 0x16,
	FIELD_PRODUCT_ID    = 0x30,
	FIELD_VERSION       = 0x31,
	FIELD_RESET         = 0x33,
	FIELD_READY         = 0x39,
	FIELD_PARITY_MODE   = 0x3F,
	FIELD_CHANNEL0      = 0x40,
};

/* DCMODE and CMODE flags (AMBE-3000R manual Tables 14, 15, 36). */
#define FLAG_LOST_FRAME   0x0004
#define FLAG_VOICE_ACTIVE 0x0002
#define FLAG_DATA_INVALID 0x0020

/* The 12 rate control words of the DMR AMBE+2 rate, 3600 bit/s. */
static const uint8_t rate_dmr[12] = {
	0x04, 0x31, 0x07, 0x54, 0x24, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x6F, 0x48,
};

static const char product_name[] = "AMBE3000R";
static const char version_string[] =
	"V120.E100.XXXX.C106.G514.R009.B0010411.C0020208";

typedef struct {
	opendmr_decoder_t *decoder;
	opendmr_encoder_t *encoder;
	bool lost;
	int repeats;
	bool have_last;
	int16_t last[FRAME_SAMPLES];
} channel_t;

static channel_t channels[MAX_CHANNELS];
static int channel_count = 1;
static bool parity_on = true;
static bool speech_format_on;
static bool verbose;

static volatile sig_atomic_t stopping;

static void on_signal(int signum)
{
	(void)signum;
	stopping = 1;
}

static double elapsed_seconds(void)
{
	struct timespec ts;

	clock_gettime(CLOCK_MONOTONIC, &ts);
	return (double)ts.tv_sec + (double)ts.tv_nsec / 1e9;
}

static void log_msg(const char *fmt, ...)
{
	struct timespec ts;
	struct tm tm;
	char stamp[32];
	va_list args;

	clock_gettime(CLOCK_REALTIME, &ts);
	localtime_r(&ts.tv_sec, &tm);
	strftime(stamp, sizeof(stamp), "%Y-%m-%dT%H:%M:%S", &tm);
	fprintf(stderr, "%s.%03ldZ ambeserver: ", stamp, ts.tv_nsec / 1000000L);
	va_start(args, fmt);
	vfprintf(stderr, fmt, args);
	va_end(args);
	fputc('\n', stderr);
	fflush(stderr);
}

/* wrap appends the header and the parity field of a packet around the
 * fields, which count n, and returns its length. A parity field is a
 * FIELD_PARITY byte and the XOR of every byte after the start byte, up to
 * the parity field itself included (AMBE-3000R manual section 6.5.5). */
static size_t wrap(uint8_t *out, uint8_t type, const uint8_t *fields,
		   size_t n)
{
	size_t length = n + (parity_on ? 2 : 0);
	size_t at;

	out[0] = START_BYTE;
	out[1] = (uint8_t)(length >> 8);
	out[2] = (uint8_t)(length & 0xFF);
	out[3] = type;
	if (n)
		memcpy(out + HEADER_LEN, fields, n);
	at = HEADER_LEN + n;
	if (parity_on) {
		uint8_t check = 0;
		size_t i;

		out[at] = FIELD_PARITY;
		for (i = 1; i <= at; i++)
			check ^= out[i];
		out[at + 1] = check;
		at += 2;
	}
	return at;
}

/* parse splits a packet into its type and its fields, the parity field
 * removed. It returns false for anything that is not one whole packet with
 * a correct parity byte. */
static bool parse(const uint8_t *b, size_t n, uint8_t *type,
		  const uint8_t **fields, size_t *field_count)
{
	size_t length;
	const uint8_t *f;
	size_t fn;

	if (n < HEADER_LEN + 2 || b[0] != START_BYTE)
		return false;
	length = ((size_t)b[1] << 8) | b[2];
	if (length > MAX_LENGTH || HEADER_LEN + length > n)
		return false;
	if (b[3] > TYPE_SPEECH)
		return false;
	f = b + HEADER_LEN;
	fn = length;
	if (fn >= 2 && f[fn - 2] == FIELD_PARITY) {
		uint8_t check = 0;
		size_t i;

		for (i = 1; i < HEADER_LEN + fn - 1; i++)
			check ^= b[i];
		if (f[fn - 1] != check)
			return false;
		fn -= 2;
	}
	*type = b[3];
	*fields = f;
	*field_count = fn;
	return true;
}

static void reset_channel(int channel)
{
	channel_t *c = &channels[channel];

	if (c->decoder)
		opendmr_decoder_reset(c->decoder);
	if (c->encoder)
		opendmr_encoder_reset(c->encoder);
	c->lost = false;
	c->repeats = 0;
	c->have_last = false;
	memset(c->last, 0, sizeof(c->last));
}

static bool check_channel(int channel)
{
	return channel >= 0 && channel < channel_count;
}

/* Answer the control fields of a request, mirroring them in the order of
 * the request, which is what the client matches its reply against
 * (AMBE-3000R manual Tables 60 to 79). */
static size_t handle_control(const uint8_t *f, size_t fn, uint8_t *out)
{
	uint8_t reply[256];
	size_t rn = 0;
	size_t i = 0;

	while (i < fn) {
		uint8_t id = f[i];
		int channel = 0;

		if (id >= FIELD_CHANNEL0 && id <= FIELD_CHANNEL0 + MAX_CHANNELS - 1) {
			channel = id - FIELD_CHANNEL0;
			if (!check_channel(channel)) {
				log_msg("request for channel %d, which is off", channel);
				reply[rn++] = id;
				reply[rn++] = 0x01;
			} else {
				reply[rn++] = id;
				reply[rn++] = 0x00;
			}
			i++;
			continue;
		}

		switch (id) {
		case FIELD_PARITY_MODE:
			if (i + 1 >= fn) {
				log_msg("short PKT_PARITYMODE");
				goto done;
			}
			parity_on = f[i + 1] != 0;
			reply[rn++] = id;
			reply[rn++] = 0x00;
			i += 2;
			break;
		case FIELD_PRODUCT_ID:
			reply[rn++] = id;
			memcpy(reply + rn, product_name, sizeof(product_name));
			rn += sizeof(product_name);
			i++;
			break;
		case FIELD_VERSION:
			reply[rn++] = id;
			memcpy(reply + rn, version_string, sizeof(version_string));
			rn += sizeof(version_string);
			i++;
			break;
		case FIELD_RATE_P:
			if (i + 12 >= fn) {
				log_msg("short PKT_RATEP");
				goto done;
			}
			if (memcmp(f + i + 1, rate_dmr, sizeof(rate_dmr)) != 0)
				log_msg("rate control words are not the DMR rate");
			reply[rn++] = id;
			reply[rn++] = 0x00;
			i += 13;
			break;
		case FIELD_INIT:
			if (i + 1 >= fn) {
				log_msg("short PKT_INIT");
				goto done;
			}
			reset_channel(channel);
			reply[rn++] = id;
			reply[rn++] = 0x00;
			i += 2;
			break;
		case FIELD_SPEECH_FORMAT:
			if (i + 2 >= fn) {
				log_msg("short PKT_SPCHFMT");
				goto done;
			}
			if (f[i + 1] != 0x00 || f[i + 2] != 0x01) {
				log_msg("PKT_SPCHFMT %02x%02x is not 0x0001",
					f[i + 1], f[i + 2]);
				reply[rn++] = id;
				reply[rn++] = 0x01;
			} else {
				speech_format_on = true;
				reply[rn++] = id;
				reply[rn++] = 0x00;
			}
			i += 3;
			break;
		case FIELD_DCMODE: {
			uint16_t mode;

			if (i + 2 >= fn) {
				log_msg("short PKT_DCMODE");
				goto done;
			}
			mode = (uint16_t)(f[i + 1] << 8 | f[i + 2]);
			if (mode & ~FLAG_LOST_FRAME) {
				log_msg("PKT_DCMODE 0x%04x sets flags other than LOST_FRAME",
					mode);
				reply[rn++] = id;
				reply[rn++] = 0x01;
			} else {
				channels[channel].lost = (mode & FLAG_LOST_FRAME) != 0;
				if (!channels[channel].lost) {
					channels[channel].repeats = 0;
					channels[channel].have_last = false;
					memset(channels[channel].last, 0,
					       sizeof(channels[channel].last));
				}
				reply[rn++] = id;
				reply[rn++] = 0x00;
			}
			i += 3;
			break;
		}
		case FIELD_RESET:
			for (int c = 0; c < channel_count; c++)
				reset_channel(c);
			speech_format_on = false;
			reply[0] = FIELD_READY;
			return wrap(out, TYPE_CONTROL, reply, 1);
		default:
			log_msg("unknown control field 0x%02x", id);
			reply[rn++] = id;
			reply[rn++] = 0x01;
			goto done;
		}
	}

done:
	return rn ? wrap(out, TYPE_CONTROL, reply, rn) : 0;
}

/* Answer a channel packet: decode the 72-bit frame, or repeat the frame
 * before for a lost frame, and reply with a speech packet. */
static size_t handle_channel(const uint8_t *f, size_t fn, uint8_t *out)
{
	channel_t *c;
	const uint8_t *slot = NULL;
	size_t slot_len = 0;
	uint16_t mode = 0;
	bool has_mode = false;
	bool has_slot = false;
	int channel = 0;
	size_t i = 0;
	uint8_t reply[16 + FRAME_SAMPLES * 2];
	size_t rn = 0;
	uint16_t flags = 0;
	int16_t pcm[FRAME_SAMPLES];

	while (i < fn) {
		uint8_t id = f[i];

		if (id >= FIELD_CHANNEL0 && id <= FIELD_CHANNEL0 + MAX_CHANNELS - 1) {
			channel = id - FIELD_CHANNEL0;
			i++;
			continue;
		}
		if (id == FIELD_CMODE) {
			if (i + 2 >= fn) {
				log_msg("short CMODE field");
				return 0;
			}
			mode = (uint16_t)(f[i + 1] << 8 | f[i + 2]);
			has_mode = true;
			i += 3;
			continue;
		}
		if (id == FIELD_CHANNEL_DATA) {
			size_t bits, bytes;

			if (i + 1 >= fn) {
				log_msg("short CHAND field");
				return 0;
			}
			bits = f[i + 1];
			bytes = (bits + 7) / 8;
			if (i + 2 + bytes > fn) {
				log_msg("CHAND field of %zu bits runs past the packet", bits);
				return 0;
			}
			slot = f + i + 2;
			slot_len = bytes;
			has_slot = true;
			i += 2 + bytes;
			continue;
		}
		log_msg("unknown channel field 0x%02x", id);
		return 0;
	}

	if (!check_channel(channel)) {
		log_msg("channel packet for channel %d, which is off", channel);
		return 0;
	}
	if (has_mode && (mode & ~FLAG_LOST_FRAME)) {
		log_msg("CMODE 0x%04x sets flags other than LOST_FRAME", mode);
		return 0;
	}
	c = &channels[channel];
	if (has_mode)
		c->lost = (mode & FLAG_LOST_FRAME) != 0;

	if (!c->decoder && !(c->decoder = opendmr_decoder_create())) {
		log_msg("cannot create the decoder");
		return 0;
	}

	if (c->lost) {
		c->repeats++;
		if (c->have_last && c->repeats <= 2) {
			memcpy(pcm, c->last, sizeof(pcm));
			flags = FLAG_DATA_INVALID | FLAG_VOICE_ACTIVE;
			if (verbose)
				log_msg("lost frame: repeated frame %d", c->repeats);
		} else {
			memset(pcm, 0, sizeof(pcm));
			flags = FLAG_DATA_INVALID;
			if (verbose)
				log_msg("lost frame: comfort noise");
		}
	} else {
		int errs = 0;

		if (!has_slot || slot_len != FRAME_BYTES ||
		    !opendmr_decode(c->decoder, slot, pcm, &errs)) {
			log_msg("cannot decode the frame (slot %s, %zu bytes)",
				has_slot ? "present" : "absent",
				has_slot ? slot_len : 0);
			memset(pcm, 0, sizeof(pcm));
			memcpy(c->last, pcm, sizeof(pcm));
			c->repeats = 0;
			flags = FLAG_DATA_INVALID;
		} else {
			if (verbose && errs)
				log_msg("decoded a frame with %d bit errors", errs);
			memcpy(c->last, pcm, sizeof(pcm));
			c->have_last = true;
			c->repeats = 0;
			flags = FLAG_VOICE_ACTIVE;
		}
	}

	if (channel > 0)
		reply[rn++] = (uint8_t)(FIELD_CHANNEL0 + channel);
	reply[rn++] = FIELD_SPEECH_DATA;
	reply[rn++] = FRAME_SAMPLES;
	for (i = 0; i < FRAME_SAMPLES; i++) {
		uint16_t v = (uint16_t)pcm[i];

		reply[rn++] = (uint8_t)(v >> 8);
		reply[rn++] = (uint8_t)(v & 0xFF);
	}
	if (speech_format_on) {
		reply[rn++] = FIELD_CMODE;
		reply[rn++] = (uint8_t)(flags >> 8);
		reply[rn++] = (uint8_t)(flags & 0xFF);
	}
	return wrap(out, TYPE_SPEECH, reply, rn);
}

/* Answer a speech packet: encode the PCM samples and reply with a channel
 * packet of one 72-bit frame. */
static size_t handle_speech(const uint8_t *f, size_t fn, uint8_t *out)
{
	uint8_t frame[FRAME_BYTES] = { 0 };
	int16_t pcm[FRAME_SAMPLES];
	uint8_t reply[16];
	size_t rn = 0;
	int channel = 0;
	size_t samples = 0;
	size_t i = 0;
	bool has_pcm = false;

	while (i < fn) {
		uint8_t id = f[i];

		if (id >= FIELD_CHANNEL0 && id <= FIELD_CHANNEL0 + MAX_CHANNELS - 1) {
			channel = id - FIELD_CHANNEL0;
			i++;
			continue;
		}
		if (id == FIELD_SPEECH_DATA) {
			size_t n;

			if (i + 1 >= fn) {
				log_msg("short SPEECHD field");
				return 0;
			}
			n = f[i + 1];
			if (i + 2 + 2 * n > fn) {
				log_msg("SPEECHD field of %zu samples runs past the packet", n);
				return 0;
			}
			if (n >= OPENDMR_PCM_SAMPLES) {
				for (size_t k = 0; k < FRAME_SAMPLES; k++)
					pcm[k] = (int16_t)(f[i + 2 + 2 * k] << 8 |
							   f[i + 3 + 2 * k]);
				samples = FRAME_SAMPLES;
				has_pcm = true;
			}
			i += 2 + 2 * n;
			continue;
		}
		log_msg("unknown speech field 0x%02x", id);
		return 0;
	}

	if (!check_channel(channel)) {
		log_msg("speech packet for channel %d, which is off", channel);
		return 0;
	}
	if (!has_pcm) {
		log_msg("speech packet without a SPEECHD field");
		return 0;
	}

	if (!channels[channel].encoder) {
		channels[channel].encoder = opendmr_encoder_create();
		if (!channels[channel].encoder) {
			log_msg("cannot create the encoder");
			return 0;
		}
	}
	if (samples != FRAME_SAMPLES ||
	    !opendmr_encode(channels[channel].encoder, pcm, frame)) {
		log_msg("cannot encode the audio");
		memset(frame, 0, sizeof(frame));
	}

	if (channel > 0)
		reply[rn++] = (uint8_t)(FIELD_CHANNEL0 + channel);
	reply[rn++] = FIELD_CHANNEL_DATA;
	reply[rn++] = FRAME_BITS;
	memcpy(reply + rn, frame, FRAME_BYTES);
	rn += FRAME_BYTES;
	return wrap(out, TYPE_CHANNEL, reply, rn);
}

static size_t handle(const uint8_t *in, size_t n, double *work_ms,
		     uint8_t *type_out)
{
	const uint8_t *fields;
	size_t field_count;
	uint8_t type;
	double t0;
	uint8_t out[MAX_PACKET];
	size_t out_len = 0;

	*type_out = 0xFF;
	if (n == 0 || in[0] != START_BYTE)
		return 0; /* the 350 zero bytes that end a packet mid-way */
	if (!parse(in, n, &type, &fields, &field_count)) {
		log_msg("dropped a datagram of %zu bytes that is not a packet", n);
		return 0;
	}
	*type_out = type;

	t0 = elapsed_seconds();
	switch (type) {
	case TYPE_CONTROL:
		out_len = handle_control(fields, field_count, out);
		break;
	case TYPE_CHANNEL:
		out_len = handle_channel(fields, field_count, out);
		break;
	case TYPE_SPEECH:
		out_len = handle_speech(fields, field_count, out);
		break;
	default:
		break;
	}
	if (work_ms)
		*work_ms = (elapsed_seconds() - t0) * 1000.0;
	return out_len;
}

static void usage(FILE *stream)
{
	fprintf(stream,
		"Usage: ambeserver [-b BIND] [-p PORT] [-c CHANNELS] [-v]\n"
		"  -b BIND      address to listen on (default 127.0.0.1)\n"
		"  -p PORT      UDP port to listen on (default 2460)\n"
		"  -c CHANNELS  vocoder channels, 1 to 3 (default 1)\n"
		"  -v           log every frame\n");
}

static int parse_int(const char *text, int low, int high, int *value)
{
	char *end;
	long v;

	errno = 0;
	v = strtol(text, &end, 10);
	if (errno || end == text || *end || v < low || v > high)
		return -1;
	*value = (int)v;
	return 0;
}

int main(int argc, char **argv)
{
	const char *bind_address = "127.0.0.1";
	int port = 2460;
	int opt;
	int fd;
	struct sockaddr_in addr;
	struct sigaction sa;
	uint64_t datagrams = 0;
	uint64_t frames = 0;
	uint64_t replies = 0;

	while ((opt = getopt(argc, argv, "b:p:c:vh")) != -1) {
		switch (opt) {
		case 'b':
			bind_address = optarg;
			break;
		case 'p':
			if (parse_int(optarg, 1, 65535, &port) < 0) {
				fprintf(stderr, "ambeserver: bad port %s\n", optarg);
				return 2;
			}
			break;
		case 'c':
			if (parse_int(optarg, 1, MAX_CHANNELS, &channel_count) < 0) {
				fprintf(stderr, "ambeserver: bad channel count %s\n", optarg);
				return 2;
			}
			break;
		case 'v':
			verbose = true;
			break;
		case 'h':
			usage(stdout);
			return 0;
		default:
			usage(stderr);
			return 2;
		}
	}

	memset(&sa, 0, sizeof(sa));
	sa.sa_handler = on_signal;
	sigaction(SIGINT, &sa, NULL);
	sigaction(SIGTERM, &sa, NULL);
	signal(SIGPIPE, SIG_IGN);

	fd = socket(AF_INET, SOCK_DGRAM, 0);
	if (fd < 0) {
		log_msg("socket: %s", strerror(errno));
		return 1;
	}
	{
		int one = 1;

		setsockopt(fd, SOL_SOCKET, SO_REUSEADDR, &one, sizeof(one));
	}

	memset(&addr, 0, sizeof(addr));
	addr.sin_family = AF_INET;
	addr.sin_port = htons((uint16_t)port);
	if (inet_pton(AF_INET, bind_address, &addr.sin_addr) != 1) {
		log_msg("address %s is not an IPv4 address", bind_address);
		return 1;
	}
	if (bind(fd, (struct sockaddr *)&addr, sizeof(addr)) < 0) {
		log_msg("bind %s:%d: %s", bind_address, port, strerror(errno));
		return 1;
	}

	log_msg("listening on %s:%d with %d channel(s), software AMBE+2 codec",
		bind_address, port, channel_count);

	for (int c = 0; c < channel_count; c++) {
		channels[c].decoder = opendmr_decoder_create();
		channels[c].encoder = opendmr_encoder_create();
		if (!channels[c].decoder || !channels[c].encoder) {
			log_msg("cannot create the vocoder for channel %d", c);
			return 1;
		}
	}

	while (!stopping) {
		struct sockaddr_in from;
		socklen_t from_len = sizeof(from);
		uint8_t in[MAX_PACKET + 64];
		ssize_t n;
		double work_ms = 0;
		uint8_t out[MAX_PACKET];
		uint8_t type = 0xFF;
		size_t out_len;

		n = recvfrom(fd, in, sizeof(in), 0, (struct sockaddr *)&from,
			     &from_len);
		if (n < 0) {
			if (errno == EINTR)
				continue;
			log_msg("recvfrom: %s", strerror(errno));
			break;
		}
		out_len = handle(in, (size_t)n, &work_ms, &type);
		datagrams++;
		if (type != TYPE_CONTROL)
			frames++;
		if (!out_len)
			continue;
		if (sendto(fd, out, out_len, 0, (struct sockaddr *)&from,
			   from_len) < 0) {
			log_msg("sendto: %s", strerror(errno));
			continue;
		}
		replies++;
		if (verbose) {
			struct sockaddr_in a = from;
			char text[INET_ADDRSTRLEN];

			inet_ntop(AF_INET, &a.sin_addr, text, sizeof(text));
			log_msg("%s:%d packets %llu frames %llu replies %llu work %.2f ms",
				text, ntohs(a.sin_port),
				(unsigned long long)datagrams,
				(unsigned long long)frames,
				(unsigned long long)replies, work_ms);
		}
	}

	log_msg("stopping after %llu datagrams, %llu frames, %llu replies",
		(unsigned long long)datagrams, (unsigned long long)frames,
		(unsigned long long)replies);
	close(fd);
	for (int c = 0; c < channel_count; c++) {
		opendmr_decoder_destroy(channels[c].decoder);
		opendmr_encoder_destroy(channels[c].encoder);
	}
	return 0;
}
