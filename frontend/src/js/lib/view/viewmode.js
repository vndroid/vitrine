import util from '../util/index.js';
import event from '../core/event.js';
import resource from '../core/resource.js';
import allsettings from '../core/settings.js';
import sidebar from './sidebar.js';
import base from './base.js';
import view from './view.js';
const {each, dom, asButton} = util;



const settings = Object.assign({
    modeToggle: false
}, allsettings.view);
const settingsTpl =
        '<div id="viewmode-settings" class="block l10n_al-view" role="group"><h1 class="l10n-view">View</h1></div>';
const modeTpl =
        `<div id="viewmode-[MODE]" class="button mode">
            <img src="${resource.image('view-[MODE]')}" alt=""/>
        </div>`;
const sizeTpl =
        '<input id="viewmode-size" class="l10n_al-size" type="range" min="0" max="0" value="0">';
const toggleTpl =
        `<div id="viewmode-toggle" class="tool">
            <img alt=""/>
        </div>`;
let modes;
let sizes;


const onChanged = (mode, size) => {
    dom('#viewmode-settings .mode').rmCls('active').attr('aria-pressed', false);
    dom('#viewmode-' + mode).addCls('active').attr('aria-pressed', true);

    // Each view has its own steps. The size stays when the view changes, so it
    // can be one that this view shows like another one.
    const shown = view.cropSize(size, mode);
    sizes = view.getSizes(mode);
    const $slider = dom('#viewmode-size')
        .attr('max', sizes.length - 1)
        .val(sizes.findIndex(s => view.cropSize(s, mode) === shown))
        .attr('aria-valuetext', shown + ' px');
    if (sizes.length > 1) {
        $slider.rmCls('invisible');
    } else {
        $slider.addCls('invisible');
    }

    if (settings.modeToggle === 'next') {
        mode = modes[(modes.indexOf(mode) + 1) % modes.length];
    }
    dom('#viewmode-toggle img').attr('src', resource.image('view-' + mode));
};

const addSettings = () => {
    const hasSizes = modes.some(mode => view.getSizes(mode).length > 1);
    if (modes.length < 2 && !hasSizes) {
        return;
    }

    const $viewBlock = dom(settingsTpl);

    if (modes.length > 1) {
        each(modes, mode => {
            asButton(dom(modeTpl.replace(/\[MODE\]/g, mode)), mode)
                .on('click', () => {
                    view.setMode(mode);
                    // it covers a part of the list
                    sidebar.close();
                })
                .appTo($viewBlock);
        });
    }

    if (hasSizes) {
        dom(sizeTpl)
            .on('input', ev => view.setSize(sizes[ev.target.valueAsNumber]))
            .on('change', ev => view.setSize(sizes[ev.target.valueAsNumber]))
            .appTo($viewBlock);
    }

    $viewBlock.appTo(sidebar.$el);
};

const onToggle = () => {
    const mode = view.getMode();
    const nextIdx = (modes.indexOf(mode) + 1) % modes.length;
    const nextMode = modes[nextIdx];

    view.setMode(nextMode);
};

const addToggle = () => {
    if (settings.modeToggle && modes.length > 1) {
        asButton(dom(toggleTpl), 'view')
            .on('click', onToggle)
            .appTo(base.$toolbar);
    }
};

const init = () => {
    modes = view.getModes();

    addSettings();
    addToggle();
    onChanged(view.getMode(), view.getSize());

    event.sub('view.mode.changed', onChanged);
};


init();
