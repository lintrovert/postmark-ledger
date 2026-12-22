import { createApp } from 'vue'
import App from './App.vue'
import './style.css'
import {installLocale} from './locale'
installLocale()
createApp(App).mount('#app')
