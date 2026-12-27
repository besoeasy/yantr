import { createRouter, createWebHashHistory } from 'vue-router'
import { metricDomain } from './lib/metricDomains.js'
import NodesList from './views/NodesList.vue'
import NodePage from './views/NodePage.vue'

// Views load on demand so the first paint ships less JavaScript and heavy
// pages (storage, settings, deploy) are parsed only when opened.
const loadNodeOverview = () => import('./views/NodeOverview.vue')
const loadNodeContainers = () => import('./views/NodeContainers.vue')
const loadContainerPage = () => import('./views/ContainerPage.vue')
const loadNodeVolumes = () => import('./views/NodeVolumes.vue')
const loadNodeBrowsers = () => import('./views/NodeBrowsers.vue')
const loadNodeMetricPage = () => import('./views/NodeMetricPage.vue')
const loadAccessPage = () => import('./views/AccessPage.vue')
const loadDeployPage = () => import('./views/DeployPage.vue')
const loadStackPage = () => import('./views/StackPage.vue')
const loadStackFilesPage = () => import('./views/StackFilesPage.vue')
const loadSettingsView = () => import('./views/SettingsView.vue')
const loadPanelKeyView = () => import('./views/PanelKeyView.vue')
const loadAddNodePage = () => import('./views/AddNodePage.vue')
const loadTemplatesPage = () => import('./views/TemplatesPage.vue')
const loadTemplateDetailPage = () => import('./views/TemplateDetailPage.vue')

const router = createRouter({
  history: createWebHashHistory(),
  scrollBehavior(to, from, savedPosition) {
    if (savedPosition) return savedPosition
    if (to.hash) return { el: to.hash }
    return { top: 0 }
  },
  routes: [
    { path: '/', redirect: '/nodes' },

    {
      path: '/nodes',
      name: 'nodes',
      component: NodesList,
      meta: { title: 'Nodes', nav: 'nodes' },
    },
    {
      path: '/nodes/add',
      name: 'node-add',
      component: loadAddNodePage,
      meta: { title: 'Install node', nav: 'nodes' },
    },

    // Every resource owned by a node lives under /nodes/:id inside NodePage.
    {
      path: '/nodes/:id',
      component: NodePage,
      meta: { nav: 'nodes' },
      children: [
        {
          path: '',
          name: 'node',
          component: loadNodeOverview,
          meta: { title: 'Overview', nav: 'nodes', tab: 'overview' },
        },
        {
          // Stacks now live on the node Overview; old links/bookmarks land there.
          path: 'stacks',
          redirect: (to) => ({
            name: 'node',
            params: { id: to.params.id },
            hash: '#stacks',
          }),
        },
        {
          path: 'stacks/:stackId',
          name: 'stack',
          component: loadStackPage,
          meta: { title: 'Stack', nav: 'nodes', tab: 'overview' },
        },
        {
          path: 'stacks/:stackId/files',
          name: 'stack-files',
          component: loadStackFilesPage,
          meta: { title: 'Stack files', nav: 'nodes', tab: 'overview' },
        },
        {
          path: 'containers',
          name: 'node-containers',
          component: loadNodeContainers,
          meta: { title: 'Containers', nav: 'nodes', tab: 'containers' },
        },
        {
          path: 'containers/:containerId',
          name: 'container',
          component: loadContainerPage,
          meta: { title: 'Container', nav: 'nodes', tab: 'containers' },
        },
        {
          path: 'storage',
          name: 'node-storage',
          component: loadNodeVolumes,
          meta: { title: 'Container storage', nav: 'nodes', tab: 'storage' },
        },
        {
          path: 'browsers',
          name: 'node-browsers',
          component: loadNodeBrowsers,
          meta: { title: 'Browsers', nav: 'nodes', tab: 'browsers' },
        },
        {
          path: 'sharing',
          name: 'node-sharing',
          component: loadAccessPage,
          meta: { title: 'Sharing', nav: 'nodes', tab: 'sharing' },
        },
        {
          path: 'deploy',
          name: 'node-deploy',
          component: loadDeployPage,
          meta: { title: 'Deploy stack', nav: 'nodes', tab: 'deploy' },
        },
        {
          path: 'deploy/:slug',
          name: 'node-deploy-template',
          component: loadDeployPage,
          meta: { title: 'Deploy stack', nav: 'nodes', tab: 'deploy' },
        },
        {
          path: 'metrics/:domain',
          name: 'node-metric',
          component: loadNodeMetricPage,
          meta: { title: 'Metrics', nav: 'nodes', tab: 'metrics' },
          beforeEnter(to) {
            const domain = metricDomain(String(to.params.domain || ''))
            if (!domain) return { name: 'node', params: { id: to.params.id } }
            to.meta.title = domain.title
            return true
          },
        },
      ],
    },

    {
      path: '/templates',
      name: 'templates',
      component: loadTemplatesPage,
      meta: { title: 'Templates', nav: 'templates' },
    },
    {
      path: '/templates/:slug',
      name: 'template-detail',
      component: loadTemplateDetailPage,
      meta: { title: 'Template', nav: 'templates' },
    },

    {
      path: '/settings',
      name: 'settings',
      component: loadSettingsView,
      meta: { title: 'Settings', nav: 'settings' },
    },
    {
      path: '/key',
      name: 'key',
      component: loadPanelKeyView,
      meta: { title: 'Panel key', nav: 'key' },
    },

    { path: '/:pathMatch(.*)*', redirect: '/nodes' },
  ],
})

router.afterEach((to) => {
  const title = to.meta?.title
  document.title = title ? `${title} · yantr` : 'yantr'
})

export default router
