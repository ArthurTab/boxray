import '@fontsource-variable/instrument-sans'
import {createApp} from 'vue'

import '@/styles/main.css'

import App from './App.vue'
import {i18n} from './i18n'
import pinia from './pinia'
import router from './router'

document.documentElement.lang = i18n.global.locale.value

createApp(App)
	.use(pinia)
	.use(router)
	.use(i18n)
	.mount('#app')
