/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: {
    extend: {
      fontFamily: {
        sans: ['Inter', 'system-ui', '-apple-system', 'Segoe UI', 'sans-serif'],
        mono: ['ui-monospace', 'SFMono-Regular', 'Menlo', 'monospace'],
      },
      colors: {
        surface: {
          base: '#f6f7f9',
          raised: '#ffffff',
          sunken: '#eef0f4',
        },
        ink: {
          strong: '#10131a',
          DEFAULT: '#2b3140',
          muted: '#646d80',
          faint: '#8d95a5',
        },
        line: {
          DEFAULT: '#e3e6ec',
          strong: '#cfd4de',
        },
        accent: {
          DEFAULT: '#2563eb',
          soft: '#e8eefc',
        },
        signal: {
          online: '#128a5b',
          onlineSoft: '#e2f4ec',
          offline: '#9aa3b2',
          offlineSoft: '#eef0f4',
          warn: '#b45309',
          danger: '#be2d2d',
        },
        metric: {
          temperature: '#d9731a',
          humidity: '#1d7fa8',
        },
      },
      boxShadow: {
        card: '0 1px 2px rgba(16, 19, 26, 0.04), 0 1px 3px rgba(16, 19, 26, 0.06)',
        panel: '-8px 0 24px rgba(16, 19, 26, 0.08)',
      },
      transitionDuration: {
        150: '150ms',
      },
    },
  },
  plugins: [],
}
