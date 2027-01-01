import js from '@eslint/js'
import globals from 'globals'
import svelte from 'eslint-plugin-svelte'
import ts from 'typescript-eslint'
import svelteConfig from './svelte.config.js'

export default ts.config(
  { ignores: ['dist/', 'wailsjs/', 'node_modules/'] },
  js.configs.recommended,
  ...ts.configs.recommended,
  ...svelte.configs.recommended,
  {
    languageOptions: { globals: globals.browser },
    rules: {
      // The Go bindings are untyped on purpose (see src/lib/api.ts).
      '@typescript-eslint/no-explicit-any': 'off',
      // localStorage and clipboard failures are ignored on purpose.
      'no-empty': ['error', { allowEmptyCatch: true }],
      // Effects read values just to depend on them, and `a && b()` is used throughout.
      '@typescript-eslint/no-unused-expressions': 'off',
      // Most lists are short and static, and the plain Maps are not meant to be reactive.
      'svelte/require-each-key': 'off',
      'svelte/prefer-svelte-reactivity': 'off',
      // svelte-check decides which warnings exist.
      'svelte/no-unused-svelte-ignore': 'off',
    },
  },
  {
    files: ['**/*.svelte', '**/*.svelte.ts'],
    languageOptions: { parserOptions: { parser: ts.parser, svelteConfig } },
  },
)
