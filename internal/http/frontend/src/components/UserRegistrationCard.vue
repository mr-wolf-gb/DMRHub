<!--
  SPDX-License-Identifier: AGPL-3.0-or-later
  DMRHub - Run a DMR network server in a single binary
  Copyright (C) 2023-2026 Jacob McSwain

  This program is free software: you can redistribute it and/or modify
  it under the terms of the GNU Affero General Public License as published by
  the Free Software Foundation, either version 3 of the License, or
  (at your option) any later version.

  This program is distributed in the hope that it will be useful,
  but WITHOUT ANY WARRANTY; without even the implied warranty of
  MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
  GNU Affero General Public License for more details.

  You should have received a copy of the GNU Affero General Public License
  along with this program. If not, see <https://www.gnu.org/licenses/>.

  The source code is available at <https://github.com/USA-RedDragon/DMRHub>
-->

<template>
  <form @submit.prevent="handleRegister(!v$.$invalid)">
    <Card>
      <CardHeader>
        <CardTitle>{{ title || t('auth.registrationCard.title') }}</CardTitle>
      </CardHeader>
      <CardContent>
        <label class="field-label" for="dmr_id">{{ t('auth.registrationCard.dmrId') }}</label>
        <ShadInput
          id="dmr_id"
          type="text"
          v-model="v$.dmr_id.$model"
          :aria-invalid="v$.dmr_id.$invalid && submitted"
        />
        <span v-if="v$.dmr_id.$error && submitted">
          <span v-for="(error, index) of v$.dmr_id.$errors" :key="index">
            <small class="field-error">{{ error.$message.replace("Value", t('auth.registrationCard.dmrId')) }}</small>
            <br />
          </span>
        </span>
        <span v-else>
          <small
            v-if="
              (v$.dmr_id.$invalid && submitted) ||
              v$.dmr_id.$pending.$response
            "
            class="field-error"
            >{{ v$.dmr_id.required.$message.replace("Value", t('auth.registrationCard.dmrId')) }}
            <br />
          </small>
        </span>
        <br />
        <label class="field-label" for="username">{{ t('auth.registrationCard.username') }}</label>
        <ShadInput
          id="username"
          type="text"
          v-model="v$.username.$model"
          :aria-invalid="v$.username.$invalid && submitted"
        />
        <span v-if="v$.username.$error && submitted">
          <span v-for="(error, index) of v$.username.$errors" :key="index">
            <small class="field-error">{{ error.$message.replace("Value", t('auth.registrationCard.username')) }}</small>
            <br />
          </span>
        </span>
        <span v-else>
          <small
            v-if="
              (v$.username.$invalid && submitted) ||
              v$.username.$pending.$response
            "
            class="field-error"
            >{{ v$.username.required.$message.replace("Value", t('auth.registrationCard.username')) }}
            <br />
          </small>
        </span>
        <br />
        <label class="field-label" for="callsign">{{ t('auth.registrationCard.callsign') }}</label>
        <ShadInput
          id="callsign"
          type="text"
          v-model="v$.callsign.$model"
          :aria-invalid="v$.callsign.$invalid && submitted"
        />
        <span v-if="v$.callsign.$error && submitted">
          <span v-for="(error, index) of v$.callsign.$errors" :key="index">
            <small class="field-error">{{ error.$message.replace("Value", t('auth.registrationCard.callsign')) }}</small>
            <br />
          </span>
        </span>
        <span v-else>
          <small
            v-if="
              (v$.callsign.$invalid && submitted) ||
              v$.callsign.$pending.$response
            "
            class="field-error"
            >{{ v$.callsign.required.$message.replace("Value", t('auth.registrationCard.callsign')) }}
            <br />
          </small>
        </span>
        <br />
        <template v-if="emailMode === 'ask'">
          <label class="field-label" for="email">{{ t('auth.registrationCard.emailOptional') }}</label>
          <ShadInput id="email" type="email" autocomplete="email" v-model="email" />
          <small class="field-help">{{ t('auth.registrationCard.emailHelp') }}</small>
          <br />
        </template>
        <p v-else-if="emailMode === 'off'" class="text-sm text-muted-foreground" data-test="no-email">
          {{ t('auth.registrationCard.noEmail') }}
        </p>
        <br v-if="emailMode === 'off'" />
        <label class="field-label" for="password">{{ t('auth.registrationCard.password') }}</label>
        <ShadInput
          id="password"
          type="password"
          v-model="v$.password.$model"
          :aria-invalid="v$.password.$invalid && submitted"
        />
        <span v-if="v$.password.$error && submitted">
          <span v-for="(error, index) of v$.password.$errors" :key="index">
            <small class="field-error">{{ error.$message.replace("Value", t('auth.registrationCard.password')) }}</small>
            <br />
          </span>
        </span>
        <span v-else>
          <small
            v-if="
              (v$.password.$invalid && submitted) ||
              v$.password.$pending.$response
            "
            class="field-error"
            >{{ v$.password.required.$message.replace("Value", t('auth.registrationCard.password')) }}
            <br />
          </small>
        </span>
        <br />
        <label class="field-label" for="confirmPassword">{{ t('auth.registrationCard.confirmPassword') }}</label>
        <ShadInput
          id="confirmPassword"
          type="password"
          v-model="v$.confirmPassword.$model"
          :aria-invalid="v$.confirmPassword.$invalid && submitted"
        />
        <span v-if="v$.confirmPassword.$error && submitted">
          <span
            v-for="(error, index) of v$.confirmPassword.$errors"
            :key="index"
          >
            <small class="field-error">{{ error.$message.replace("Value", t('auth.registrationCard.confirmPassword')) }}</small>
            <br />
          </span>
        </span>
        <span v-else>
          <small
            v-if="
              (v$.confirmPassword.$invalid && submitted) ||
              v$.confirmPassword.$pending.$response
            "
            class="field-error"
            >{{ v$.confirmPassword.required.$message.replace("Value", t('auth.registrationCard.confirmPassword')) }}
            <br />
          </small>
        </span>
      </CardContent>
      <CardFooter>
        <div class="card-footer">
          <ShadButton type="submit" variant="outline" size="sm">{{ t('auth.registrationCard.submit') }}</ShadButton>
        </div>
      </CardFooter>
    </Card>
  </form>
</template>

<script lang="ts">
import { Button as ShadButton } from '@/components/ui/button';
import {
  Card,
  CardContent,
  CardFooter,
  CardHeader,
  CardTitle,
} from '@/components/ui/card';
import { Input as ShadInput } from '@/components/ui/input';

import { useVuelidate } from '@vuelidate/core';
import { useI18n } from 'vue-i18n';
import { required, sameAs, numeric } from '@vuelidate/validators';

export default {
  components: {
    ShadButton,
    Card,
    CardContent,
    CardFooter,
    CardHeader,
    CardTitle,
    ShadInput,
  },
  setup: () => ({ v$: useVuelidate(), t: useI18n().t }),
  props: {
    'title': {
      type: String,
      default: '',
    },
    'emailMode': {
      type: String,
      default: '',
    },
  },
  emits: ['register'],
  data: function() {
    return {
      dmr_id: '',
      username: '',
      callsign: '',
      email: '',
      password: '',
      confirmPassword: '',
      submitted: false,
    };
  },
  validations() {
    return {
      dmr_id: {
        required,
        numeric,
      },
      username: {
        required,
      },
      callsign: {
        required,
      },
      password: {
        required,
      },
      confirmPassword: {
        required,
        sameAs: sameAs(this.password),
      },
    };
  },
  methods: {
    handleRegister(isFormValid: boolean) {
      this.submitted = true;
      if (!isFormValid) {
        return;
      }

      const numericID = parseInt(this.dmr_id);
      if (!numericID) {
        this.$toast.add({
          severity: 'error',
          summary: this.t('common.error'),
          detail: this.t('auth.registrationCard.dmrIdNumber'),
          life: 3000,
        });
        return;
      }
      if (this.confirmPassword != this.password) {
        this.$toast.add({
          severity: 'error',
          summary: this.t('common.error'),
          detail: this.t('auth.registrationCard.passwordMismatch'),
          life: 3000,
        });
        return;
      }
      const email = this.emailMode === 'ask' ? this.email.trim() : '';
      this.$emit('register', {
        id: numericID,
        callsign: this.callsign.trim(),
        username: this.username.trim(),
        password: this.password.trim(),
        ...(email ? { email } : {}),
      });
    },
  },
};
</script>

<style scoped>
.field-label {
  display: block;
  margin-bottom: 0.25rem;
}

.field-error {
  color: var(--primary);
}

</style>
