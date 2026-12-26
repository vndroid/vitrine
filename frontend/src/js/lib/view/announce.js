import util from '../util/index.js';
import event from '../core/event.js';
import base from './base.js';
const {dom} = util;


const win = global.window;
// screen readers read what changes in it
const $region = dom('<div id="announcement" class="sr-only" role="status"></div>').appTo(base.$root);
let timer = null;

// Announces an element, translated. Of several in a row only the last one is
// read, like the results while a filter is typed.
const announce = $content => {
    win.clearTimeout(timer);
    $region.clr();
    timer = win.setTimeout(() => {
        $region.app($content);
        event.pub('l10n.refresh', $region);
    }, 150);
};

// Announces how many folders and files are shown, where, and a note about them.
const announceItems = (items, label, note = '') => {
    const count = items.filter(item => !item.isCurrentParentFolder());
    const folders = count.filter(item => item.isFolder()).length;
    const $content = dom(
        `<p><span class="where"></span>
            <span>${folders}</span> <span class="l10n-folders">folders</span>,
            <span>${count.length - folders}</span> <span class="l10n-files">files</span>
            <span class="note"></span>
        </p>`
    );
    $content.find('.where').text(label ? label + ': ' : '');
    if (note) {
        $content.find('.note').addCls('l10n-' + note);
    }
    announce($content);
};


export default {
    announce,
    announceItems
};
