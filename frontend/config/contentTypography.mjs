const legacySizes = {
  9: 'micro', 10: 'badge', 11: 'caption', 12: 'xs', 13: 'sm', 14: 'sm', 15: 'md', 16: 'base', 17: 'lg',
}

export default {
  postcssPlugin: 'ikun-content-typography',
  OnceExit(root, { result }) {
    const file = result.opts.from?.replaceAll('\\', '/') ?? ''
    if (!file.includes('/src/') || file.includes('/node_modules/')) return

    root.walkDecls(/^font(-size)?$/, decl => {
      if (decl.source?.input.file?.includes('node_modules')) return
      const selector = decl.parent?.selector ?? ''
      if (/\.anticon(?:\b|$)|-icon\b|\bsvg\b/.test(selector) && !selector.includes(',')) return
      decl.value = decl.value.replace(/^(?:(\d{3}\s+))?(9|1[0-7])px(?=$|[\s/])/, (_, weight, size) =>
        `${weight ?? ''}var(--ikun-text-${legacySizes[size]})`)
    })
  },
}
