<template>
  <ChannelStatusV1View v-if="isV1" :embedded="embedded" />
  <ChannelStatusV2View v-else :embedded="embedded" />
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { isChannelMonitorV1Mode } from '@/utils/featureFlags'
import ChannelStatusV1View from './ChannelStatusV1View.vue'
import ChannelStatusV2View from './ChannelStatusV2View.vue'

withDefaults(defineProps<{ embedded?: boolean }>(), { embedded: false })

const isV1 = computed(() => isChannelMonitorV1Mode())
</script>
