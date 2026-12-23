import util from '../util/index.js';
import event from '../core/event.js';
import allsettings from '../core/settings.js';
const {each, dom, renderCustomHtml} = util;



const settings = Object.assign({
    enabled: false
}, allsettings.custom);

const update = (data, key) => {
    const $el = dom(`#content-${key}`);

    if (data && data[key].content) {
        $el.html(renderCustomHtml(data[key].content, data[key].type)).show();
    } else {
        $el.hide();
    }
};

// what is shown now: the same content again would load its images again
let shown = '';

// The location gets the content together with the items.
const show = item => {
    const content = JSON.stringify(item.custom);
    if (content !== shown) {
        shown = content;
        each(['header', 'footer'], key => update(item.custom, key));
    }
};

const init = () => {
    if (!settings.enabled) {
        return;
    }

    dom('<div id="content-header"></div>').hide().preTo('#content');
    dom('<div id="content-footer"></div>').hide().appTo('#content');

    event.sub('location.changed', show);
    event.sub('location.refreshed', show);
};


init();
