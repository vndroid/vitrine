import util from './util/index.js';
import config from './config.js';
import stylesheets from './core/stylesheets.js';

const {dom, awaitReady} = util;

const mains = {
    index: () => import('./main/index.js'),
    info: () => import('./main/info.js')
};
const name = dom('script[data-module]').attr('data-module');
const query = {
    action: 'get',
    setup: true,
    options: true,
    types: true
};

if (name === 'index') {
    query.theme = true;
    query.langs = true;
} else if (name === 'info') {
    query.refresh = true;
} else {
    throw new Error(`no-main-module: '${name}'`);
}

// Without the settings, for example while the server restarts, the list that came
// with the page is shown, and they are asked for again.
const loadConfig = (delay = 500) => config._update(query).catch(() => {
    dom('html').addCls('no-config');
    return new Promise(resolve => global.window.setTimeout(resolve, delay))
        .then(() => loadConfig(Math.min(delay * 2, 15000)));
});

Promise.all([loadConfig(), awaitReady().then(stylesheets.ready)])
    .then(() => dom('html').rmCls('no-config'))
    .then(() => mains[name]());
