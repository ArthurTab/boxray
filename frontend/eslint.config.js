import js from '@eslint/js'
import vueTsEslintConfig from '@vue/eslint-config-typescript'
import pluginVue from 'eslint-plugin-vue'

export default [
	// components/ui comes from the shadcn-vue command, in its own style.
	{ignores: ['dist/**', 'src/components/ui/**', 'src/client/generated/**', 'test-results/**']},
	js.configs.recommended,
	...pluginVue.configs['flat/recommended'],
	...vueTsEslintConfig(),
	{
		rules: {
			'quotes': ['error', 'single', {avoidEscape: true}],
			'comma-dangle': ['error', 'always-multiline'],
			'semi': ['error', 'never'],
			'indent': ['error', 'tab', {SwitchCase: 1}],

			'vue/block-order': ['error', {order: ['template', 'script', 'style']}],
			'vue/component-api-style': ['error', ['script-setup']],
			'vue/component-name-in-template-casing': ['error', 'PascalCase'],
			'vue/custom-event-name-casing': ['error', 'camelCase'],
			'vue/define-macros-order': 'error',
			'vue/html-indent': ['error', 'tab'],
			'vue/multi-word-component-names': ['error', {ignores: ['Home']}],
			'vue/v-on-event-hyphenation': ['error', 'never'],

			// A scan holds text that others chose: see .agents/docs/security.md.
			'vue/no-v-html': 'error',
			'no-restricted-syntax': ['error', {
				selector: 'AssignmentExpression[left.property.name=/^(innerHTML|outerHTML)$/]',
				message: 'Text of a scan must never become HTML.',
			}],
		},
	},
]
