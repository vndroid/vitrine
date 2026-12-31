import util from '../../util/index.js';
import format from '../../core/format.js';
import preview from './preview.js';
const {dom, isStr} = util;


// for the panels with the details of a package or an archive
const adjust = () => {
    if (preview.item) {
        preview.setLabels([preview.item.label, format.formatSize(preview.item.size)]);
    }
    // The panel is centered now. When a list is opened it only grows down to
    // the end of the container: the line that was clicked stays in its place.
    const el = dom('#pv-content-pkg')[0];
    if (el) {
        el.style.maxHeight = el.parentNode.offsetHeight - el.offsetTop + 'px';
    }
};

// The message for an answer without details. No connection, the error page of a
// proxy or a busy server say nothing about the file.
const messageOf = (json, messages, unreadable) => {
    const isAnswer = !!json && isStr(json.err) && json.err !== 'ERR_BUSY';
    return isAnswer ? messages[json.err] || unreadable : 'fileFailed';
};


export default {
    adjust,
    messageOf
};
