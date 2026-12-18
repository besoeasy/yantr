import { createRouter, createWebHashHistory } from 'vue-router'
import { state } from './composables/useDashboard.js'
import NodesList from './views/NodesList.vue'
import NodePage from './views/NodePage.vue'

// Views load on demand so the first paint ships less JavaScript and heavy
// pages (storage, settings, deploy) are parsed only when opened.
const loadNodeOverview = () => import('./views/NodeOverview.vue')
const loadNodeStacks = () => import('./views/NodeStacks.vue')
const loadNodeContainers = () => import('./views/NodeContainers.vue')
const loadNodeVolumes = () => import('./views/NodeVolumes.vue')
const loadAccessPage = () => import('./views/AccessPage.vue')
const loadDeployPage = () => import('./views/DeployPage.vue')
const loadStackPage = () => import('./views/StackPage.vue')
const loadStackFilesPage = () => import('./views/StackFilesPage.vue')
const loadSettingsView = () => import('./views/SettingsView.vue')
const loadAddNodePage = () => import('./views/AddNodePage.vue')
const loadAllStacks = () => import('./views/AllStacks.vue')
const loadAllStorage = () => import('./views/AllStorage.vue')

const router = createRouter({
  history: createWebHashHistory(),
  scrollBehavior(to, from, savedPosition) {
    if (savedPosition) return savedPosition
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

    // One node, three views, in the order you reach for them.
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
          path: 'stacks',
          name: 'node-stacks',
          component: loadNodeStacks,
          meta: { title: 'Stacks', nav: 'nodes', tab: 'stacks' },
        },
        {
          path: 'containers',
          name: 'node-containers',
          component: loadNodeContainers,
          meta: { title: 'Containers', nav: 'nodes', tab: 'containers' },
        },
        {
          path: 'storage',
          alias: 'volumes',
          name: 'node-storage',
          component: loadNodeVolumes,
          meta: { title: 'Storage', nav: 'nodes', tab: 'storage' },
        },
        {
          path: 'sharing',
          name: 'node-sharing',
          component: loadAccessPage,
          meta: { title: 'Sharing', nav: 'nodes', tab: 'sharing' },
        },
      ],
    },

    {
      path: '/nodes/:id/deploy',
      name: 'node-deploy',
      component: loadDeployPage,
      meta: { title: 'Deploy stack', nav: 'nodes' },
    },
    {
      path: '/nodes/:id/deploy/:slug',
      name: 'node-deploy-template',
      component: loadDeployPage,
      meta: { title: 'Deploy stack', nav: 'nodes' },
    },
    {
      path: '/containers',
      redirect: () => {
        const id = state.selectedId || state.machines[0]?.id
        return id ? `/nodes/${id}/containers` : '/nodes'
      },
    },
    {
      path: '/sharing',
      redirect: () => {
        const id = state.selectedId || state.machines[0]?.id
        return id ? `/nodes/${id}/sharing` : '/nodes'
      },
    },
    {
      path: '/storage',
      name: 'storage',
      component: loadAllStorage,
      meta: { title: 'Storage', nav: 'nodes' },
    },
    {
      path: '/stacks',
      name: 'stacks',
      component: loadAllStacks,
      meta: { title: 'Deployed stacks', nav: 'nodes' },
    },
    {
      path: '/stacks/:stackId',
      name: 'stack',
      component: loadStackPage,
      meta: { title: 'Stack', nav: 'nodes' },
    },
    {
      path: '/stacks/:stackId/files',
      name: 'stack-files',
      component: loadStackFilesPage,
      meta: { title: 'Stack files', nav: 'nodes' },
    },

    {
      path: '/settings',
      name: 'settings',
      component: loadSettingsView,
      meta: { title: 'Settings', nav: 'settings' },
    },

    { path: '/:pathMatch(.*)*', redirect: '/nodes' },
  ],
})

router.afterEach((to) => {
  const title = to.meta?.title
  document.title = title ? `${title} · yantr` : 'yantr'
})

export default router
