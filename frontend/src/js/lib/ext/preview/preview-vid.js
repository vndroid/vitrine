import util from '../../util/index.js';
import allsettings from '../../core/settings.js';
import store from '../../core/store.js';
import loadPlayer from './player.js';
import preview from './preview.js';
import subtitles from './subtitles.js';
const {dom, isNum} = util;


const storekey = 'ext/preview-vid';
const settings = Object.assign({
    enabled: false,
    autoplay: true,
    muted: true,
    subtitles: true,
    types: []
}, allsettings['preview-vid']);
const tpl = '<video id="pv-content-vid"/>';

const updateGui = () => {
    const el = dom('#pv-content-vid')[0];
    if (!el) {
        return;
    }

    const elW = el.offsetWidth;
    const elVW = el.videoWidth;
    const elVH = el.videoHeight;

    preview.setLabels([
        preview.item.label,
        String(elVW) + 'x' + String(elVH),
        String((100 * elW / elVW).toFixed(0)) + '%'
    ]);
};

// The sound is the one that the visitor chose, or the default.
const setSound = el => {
    let {isMuted, volume} = store.get(storekey) || {isMuted: settings.muted, volume: 1};
    volume = isNum(volume) && volume >= 0 && volume <= 1 ? volume : 1;
    el.muted = !!isMuted;
    el.volume = volume;
    el.addEventListener('volumechange', () => {
        // also comes for the changes above, and phones ignore the volume
        if (el.muted === !!isMuted && Math.abs(el.volume - volume) < 0.001) {
            return;
        }
        ({muted: isMuted, volume} = el);
        store.put(storekey, {isMuted, volume});
    });
};

const load = (item, onLeave) => loadPlayer(tpl, item, {
    autoplay: settings.autoplay,
    onLeave,
    prepare: el => {
        setSound(el);
        if (settings.subtitles) {
            subtitles.add(item, el, () => preview.item === item).catch(() => {/* the video plays without them */});
        }
    }
});

const init = () => {
    if (settings.enabled) {
        preview.register(settings.types, load, updateGui);
    }
};

init();
