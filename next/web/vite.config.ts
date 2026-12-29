import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { viteSingleFile } from 'vite-plugin-singlefile'

export default defineConfig(({mode}) => ({
  plugins: [vue(), ...(mode === 'prototype' ? [{
    name:'offline-preview',
    transformIndexHtml:{order:'pre' as const,handler:(html:string)=>html.replace(/<(?:meta name="(?:apple-)?mobile-web-app-[^"]+"|link rel="(?:manifest|apple-touch-icon)")[^>]*>/g,'')}
  },viteSingleFile()] : [])],
  publicDir: mode==='prototype'?false:'public',
  build: {outDir: mode==='prototype'?'preview':'dist', target:'es2022'},
  server: {host:'127.0.0.1',proxy:{'/api':'http://127.0.0.1:8091','/manifest.webmanifest':'http://127.0.0.1:8091','/app-launch':'http://127.0.0.1:8091'}}
}))
