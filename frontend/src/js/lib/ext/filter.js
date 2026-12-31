import util from '../util/index.js';
import event from '../core/event.js';
import location from '../core/location.js';
import resource from '../core/resource.js';
import allsettings from '../core/settings.js';
import base from '../view/base.js';
import view from '../view/view.js';
const {filter, debounce, parsePattern, dom, asButton, focus} = util;



const settings = Object.assign({
    enabled: false,
    advanced: false,
    debounceTime: 100,
    ignorecase: true
}, allsettings.filter);
const tpl =
        `<div id="filter" class="tool">
            <img src="${resource.image('filter')}" alt=""/>
        </div>`;
const inputTpl =
        '<input class="l10n_ph-filter l10n_al-filter" type="text" name="filter" autocomplete="off" value=""/>';
let inputIsVisible = false;
let prevPattern = '';
let regexp = null; // of the pattern, null for one that is not valid
let $filter;
let $input;


// null for a regular expression that is not valid, or not complete yet
const createRegExp = pattern => {
    try {
        return new RegExp(pattern, settings.ignorecase ? 'i' : '');
    } catch {
        return null;
    }
};

const matching = folder => filter(folder.content, item => regexp.test(item.label));

const filterItems = (pattern = '') => {
    if (pattern === prevPattern) {
        return;
    }
    prevPattern = pattern;

    if (!pattern) {
        view.setLocation();
        return;
    }

    regexp = createRegExp(pattern);
    if (!regexp) {
        view.setHint('');
        view.setItems([], 'patternInvalid');
        return;
    }
    view.setHint('noMatch');
    view.setItems(matching(location.getItem()));
};

// files came, went or changed
const onLocationRefreshed = folder => {
    if (prevPattern && regexp) {
        view.updateItems(folder, matching(folder), 'noMatch');
    }
};

const update = () => {
    $filter.find('img').attr('aria-expanded', inputIsVisible);
    if (inputIsVisible) {
        $filter.addCls('active');
        $input.addCls('active');
        filterItems(parsePattern($input.val(), settings.advanced));
    } else {
        filterItems();
        $filter.rmCls('active');
        $input.rmCls('active');
    }
};

const toggle = () => {
    inputIsVisible = !inputIsVisible;
    if (inputIsVisible) {
        event.pub('toolbar.opened', 'filter');
    }
    update();
    if (inputIsVisible) {
        $input[0].focus();
    }
};

// Both replace the list, so only one of them is open. The text stays.
const onOpened = name => {
    if (name !== 'filter' && inputIsVisible) {
        toggle();
    }
};

const reset = () => {
    inputIsVisible = false;
    $input.val('');
    update();
};

const onKeydown = ev => {
    if (ev.key === 'Escape' && inputIsVisible) {
        toggle();
        focus($filter.find('img')[0]);
    }
};

const init = () => {
    if (!settings.enabled) {
        return;
    }

    $filter = dom(tpl).appTo(base.$tools);
    $input = dom(inputTpl).appTo(base.$fields);

    asButton($filter.find('img'), 'filter').attr('aria-expanded', false).on('click', toggle);
    // a text can come without a key: pasted with the mouse, dictated, or
    // suggested by a phone
    const onInput = debounce(update, settings.debounceTime);
    $input.on('keydown', onKeydown).on('input', onInput).on('keyup', onInput);
    event.sub('location.changed', reset);
    event.sub('location.refreshed', onLocationRefreshed);
    event.sub('toolbar.opened', onOpened);
};


init();
