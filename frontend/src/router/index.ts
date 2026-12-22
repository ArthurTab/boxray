import {createRouter, createWebHashHistory} from 'vue-router'

import Home from '@/views/Home.vue'
import NodeDetails from '@/views/NodeDetails.vue'
import NotDrawn from '@/views/NotDrawn.vue'

// Panels are routes over the diagram: "back" closes them and a reload keeps them.
export default createRouter({
	// After "#", because the page may be a file on a disk.
	history: createWebHashHistory(),
	routes: [
		{
			path: '/',
			name: 'home',
			component: Home,
			children: [
				{path: 'node/:id', name: 'node.details', component: NodeDetails, props: true},
				{path: 'not-drawn', name: 'notDrawn', component: NotDrawn},
			],
		},
		{path: '/:pathMatch(.*)*', redirect: {name: 'home'}},
	],
})
