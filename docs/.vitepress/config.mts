import { defineConfig } from 'vitepress'

export default defineConfig({
  title: 'Purebox',
  description: 'Purebox — 可复现、强隔离的纯净容器主机平台，独立出口 IP、SSH 与远程桌面',

  base: '/purebox/',

  head: [
    ['meta', { name: 'keywords', content: 'purebox, clean environment, isolated container, ssh, docker, sing-box, egress ip, remote desktop, environment check' }],
    ['link', { rel: 'icon', href: '/purebox/logo.svg', type: 'image/svg+xml' }],
  ],

  locales: {
    zh: {
      label: '中文',
      lang: 'zh-CN',
      link: '/zh/',
      themeConfig: {
        nav: [
          { text: '指南', link: '/zh/guide/quickstart' },
          { text: '参考', link: '/zh/reference/api' },
        ],
        sidebar: {
          '/zh/guide/': [
            {
              text: '指南',
              items: [
                { text: '快速开始', link: '/zh/guide/quickstart' },
                { text: '部署指南', link: '/zh/guide/deployment' },
                { text: '配置参考', link: '/zh/guide/configuration' },
                { text: '架构说明', link: '/zh/guide/architecture' },
                { text: '实时推送（SSE）', link: '/zh/guide/sse-realtime' },
                { text: '本地 Dev Containers', link: '/zh/guide/cloud-claude-local' },
              ],
            },
          ],
          '/zh/reference/': [
            {
              text: '参考',
              items: [
                { text: 'API 参考', link: '/zh/reference/api' },
                { text: '故障排查', link: '/zh/reference/faq' },
              ],
            },
          ],
        },
        outline: { label: '目录' },
        docFooter: { prev: '上一页', next: '下一页' },
      },
    },
    en: {
      label: 'English',
      lang: 'en-US',
      link: '/en/',
      description: 'Purebox — reproducible, strongly isolated clean container hosts with dedicated egress IP, SSH and remote desktop.',
      themeConfig: {
        nav: [
          { text: 'Guide', link: '/en/guide/quickstart' },
          { text: 'Reference', link: '/en/reference/api' },
        ],
        sidebar: {
          '/en/guide/': [
            {
              text: 'Guide',
              items: [
                { text: 'Quick Start', link: '/en/guide/quickstart' },
                { text: 'Deployment', link: '/en/guide/deployment' },
                { text: 'Configuration', link: '/en/guide/configuration' },
                { text: 'Architecture', link: '/en/guide/architecture' },
                { text: 'Real-time Push (SSE)', link: '/en/guide/sse-realtime' },
                { text: 'Local Dev Containers', link: '/en/guide/cloud-claude-local' },
              ],
            },
          ],
          '/en/reference/': [
            {
              text: 'Reference',
              items: [
                { text: 'API Reference', link: '/en/reference/api' },
                { text: 'FAQ & Recovery', link: '/en/reference/faq' },
              ],
            },
          ],
        },
      },
    },
  },

  markdown: {
    html: false,
  },

  themeConfig: {
    logo: '/logo.svg',
    socialLinks: [
      { icon: 'github', link: 'https://github.com/inherelab/purebox' },
    ],
    search: {
      provider: 'local',
    },
  },
})
