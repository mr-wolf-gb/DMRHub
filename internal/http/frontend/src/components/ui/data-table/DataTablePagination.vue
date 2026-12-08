<script setup lang="ts" generic="TData extends Record<string, unknown>">
import { useI18n } from "vue-i18n"
import { Button as ShadButton } from "@/components/ui/button"
import type { DataTableInstance } from "./features"

defineProps<{
  table: DataTableInstance<TData>
  summary?: string
}>()

const { t } = useI18n()
</script>

<template>
  <div class="flex flex-wrap items-center justify-between gap-2">
    <div class="text-sm text-muted-foreground">
      <span v-if="table.getPageCount() > 0">
        {{ t('text.pageNumber', { p1: table.atoms.pagination.get().pageIndex + 1 }) }}
        {{ t('text.pageOf', { p1: table.getPageCount() }) }}
      </span>
      <span v-else>{{ t('text.pageNumber', { p1: table.atoms.pagination.get().pageIndex + 1 }) }}</span>
      <span v-if="summary"> · {{ summary }}</span>
    </div>
    <div class="flex items-center gap-2">
      <ShadButton
        variant="outline"
        size="sm"
        :disabled="!table.getCanPreviousPage()"
        @click="table.previousPage()"
      >
        {{ t('text.previous') }}
      </ShadButton>
      <ShadButton variant="outline" size="sm" :disabled="!table.getCanNextPage()" @click="table.nextPage()">
        {{ t('text.next') }}
      </ShadButton>
    </div>
  </div>
</template>
