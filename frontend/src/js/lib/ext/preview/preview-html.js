import util from '../../util/index.js';
import settings from '../../core/settings.js';
import preview from './preview.js';
const {dom} = util;


// The page is foreign content. The server sends it with a sandbox, so its scripts
// do not run and it has no access to vitrine; the attribute says the same in case
// a proxy removes that header.
const tpl = '<iframe id="pv-content-html" sandbox=""></iframe>';

const load = item => dom(tpl).attr('title', item.label).attr('src', item.absHref);

if (settings.preview?.enabled !== false && settings['preview-html']?.enabled) {
    preview.register(['txt-html'], load, null, {passModifiers: true});
}
