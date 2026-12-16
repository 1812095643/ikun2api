import tailwindcss from 'tailwindcss'
import autoprefixer from 'autoprefixer'
import contentTypography from './config/contentTypography.mjs'

export default {
  plugins: [tailwindcss(), autoprefixer(), contentTypography],
}
