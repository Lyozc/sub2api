import sky from '@/assets/studio/cloud-sky.svg'
import { castFiles } from './welcomeCast'

// The bundled landscape keeps both layouts usable without site-specific art.
export function studioSky(dark: boolean) {
  const image = castFiles[dark ? './cast/sky0.webp' : './cast/sky1.webp']
  if (image) return `url("${image}")`
  const colors = dark
    ? '#0c203f, #275587 48%, #665b91 83%, #152440'
    : '#685baa, #bca5ea 43%, #ffcbba 83%, #9b93c5'
  return `url("${sky}"), linear-gradient(${colors})`
}
