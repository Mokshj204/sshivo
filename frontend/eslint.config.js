import js from '@eslint/js'
import globals from 'globals'
import svelte from 'eslint-plugin-svelte'
import ts from 'typescript-eslint'
import svelteConfig from './svelte.config.js'

export default ts.config(
  { ignores: ['dist/', 'wailsjs/', 'node_modules/', '*.config.js', '*.config.ts'] },
  js.configs.recommended,
  // Type-aware rules: no `any`, nothing unsafe passed around, no forgotten promises.
  ...ts.configs.recommendedTypeChecked,
  ...svelte.configs.recommended,
  {
    linterOptions: { reportUnusedDisableDirectives: 'error' },
    languageOptions: {
      globals: globals.browser,
      parserOptions: { projectService: true, extraFileExtensions: ['.svelte'], tsconfigRootDir: import.meta.dirname },
    },
    rules: {
      '@typescript-eslint/no-explicit-any': 'error',
      '@typescript-eslint/no-non-null-assertion': 'error',
      '@typescript-eslint/consistent-type-imports': 'error',
      '@typescript-eslint/switch-exhaustiveness-check': 'error',
      '@typescript-eslint/ban-ts-comment': 'error',
      eqeqeq: ['error', 'always', { null: 'ignore' }],
      'no-console': 'error',
      'no-eval': 'error',
      'svelte/no-at-html-tags': 'error',
      // It wants to drop casts that give $state its type.
      '@typescript-eslint/no-unnecessary-type-assertion': 'off',
      // Event handlers may be async. Write `void f()` for a promise you do not wait for: App.svelte shows the error.
      '@typescript-eslint/no-misused-promises': ['error', { checksVoidReturn: false }],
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
  {
    // Tests fake the backend, including errors that are plain strings like the ones Go sends.
    files: ['src/**/*.test.ts'],
    rules: {
      '@typescript-eslint/require-await': 'off',
      '@typescript-eslint/only-throw-error': 'off',
      '@typescript-eslint/prefer-promise-reject-errors': 'off',
      '@typescript-eslint/no-non-null-assertion': 'off',
    },
  },
)
