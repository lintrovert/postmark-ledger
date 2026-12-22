import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { viteSingleFile } from 'vite-plugin-singlefile'

export default defineConfig(({mode}) => ({
  plugins: [vue(), ...(mode === 'prototype' ? [viteSingleFile()] : [])],
  build: {outDir: mode==='prototype'?'preview':'dist', target:'es2022'},
  server: {host:'127.0.0.1',proxy:{'/api':'http://127.0.0.1:8091'}}
}))
