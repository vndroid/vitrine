import util from '../../util/index.js';
import settings from '../../core/settings.js';
import preview from './preview.js';
const {dom} = util;


const win = global.window;
const tpl = '<iframe id="pv-content-pdf"></iframe>';

const load = item => {
    const viewer = new win.URL(settings.publicHref + 'pdfjs/web/viewer.html', win.location.href);
    viewer.searchParams.set('file', new win.URL(item.absHref, win.location.href).href);

    return dom(tpl).attr('title', item.label).attr('src', viewer.href);
};

if (settings.preview?.enabled !== false && settings['preview-pdf']?.enabled) {
    preview.register(['x-pdf'], load);
}
