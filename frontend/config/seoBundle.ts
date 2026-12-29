import type { Plugin } from 'vite'
import site from '../src/data/seo-site.json'
import { tutorialDocuments as docs, tutorialFaqs as faqs } from '../src/data/tutorialCatalog'

// 与教程页面共用覆盖顺序、分类和文章链接。
export function seoBundle(): Plugin {
  return {
    name: 'seo-bundle',
    apply: 'build',
    generateBundle() {
      this.emitFile({ type: 'asset', fileName: 'seo.json', source: JSON.stringify({ site, docs, faqs }) })
    },
  }
}
