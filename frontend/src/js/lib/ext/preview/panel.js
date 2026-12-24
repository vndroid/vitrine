import util from '../../util/index.js';
import format from '../../core/format.js';
import preview from './preview.js';
const {dom} = util;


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


export default {
    adjust
};
