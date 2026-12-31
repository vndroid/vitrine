import util from '../../util/index.js';
import format from '../../core/format.js';
import allsettings from '../../core/settings.js';
import loadPlayer from './player.js';
import preview from './preview.js';
const {dom} = util;


const settings = Object.assign({
    enabled: false,
    autoplay: true,
    types: []
}, allsettings['preview-aud']);
const tpl = '<audio id="pv-content-aud"/>';

const updateGui = () => {
    const el = dom('#pv-content-aud')[0];
    if (!el) {
        return;
    }

    preview.setLabels([
        preview.item.label,
        format.formatDate(el.duration * 1000, 'm:ss')
    ]);
};

const load = (item, onLeave) => loadPlayer(tpl, item, {autoplay: settings.autoplay, onLeave});

const init = () => {
    if (settings.enabled) {
        preview.register(settings.types, load, updateGui);
    }
};

init();
