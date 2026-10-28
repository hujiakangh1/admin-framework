import js from '@eslint/js'
import pluginVue from 'eslint-plugin-vue'
import globals from 'globals'
import tsParser from '@typescript-eslint/parser'

export default [
  js.configs.recommended,
  ...pluginVue.configs['flat/essential'],
  {
    name: 'app/files-to-lint',
    files: ['**/*.{js,mjs,jsx,vue}'],
    languageOptions: {
      ecmaVersion: 'latest',
      sourceType: 'module',
      globals: globals.node
    },
    rules: {
      'vue/max-attributes-per-line': 0,
      'vue/no-v-model-argument': 0,
      'vue/multi-word-component-names': 'off',
      'no-lone-blocks': 'off',
      'no-extend-native': 'off',
      'no-unused-vars': ['warn', { argsIgnorePattern: '^_', varsIgnorePattern: '^_' }],
      'vue/no-unused-vars': ['warn', { ignorePattern: '^_' }],
      'no-dupe-keys': 'warn',
      'no-useless-escape': 'warn',
      'vue/no-reserved-component-names': 'warn'
    }
  },
  {
    name: 'app/typescript-files',
    files: ['**/*.{ts,tsx}'],
    languageOptions: {
      parser: tsParser,
      globals: globals.node
    },
    rules: {
      'no-undef': 'off',
      'no-unused-vars': ['warn', { argsIgnorePattern: '^_', varsIgnorePattern: '^_' }]
    }
  },
  {
    name: 'app/vue-typescript-files',
    files: ['**/*.vue'],
    languageOptions: {
      parserOptions: {
        parser: tsParser,
        extraFileExtensions: ['.vue']
      }
    }
  },
  {
    name: 'app/files-to-ignore',
    ignores: [
      '**/dist/**',
      '**/build/*.js',
      '**/src/assets/**',
      '**/public/**',
      '**/*.d.ts'
    ]
  }
]
