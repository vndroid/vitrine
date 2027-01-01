import util from '../util/index.js';
import server from '../server.js';
import event from '../core/event.js';
import location from '../core/location.js';
import resource from '../core/resource.js';
import allsettings from '../core/settings.js';
import Item from '../model/item.js';
import base from '../view/base.js';
import view from '../view/view.js';
const {debounce, parsePattern, dom, asButton, focus} = util;



const settings = Object.assign({
    enabled: false,
    advanced: false,
    debounceTime: 300,
    ignorecase: true
}, allsettings.search);
const tpl =
        `<div id="search" class="tool">
            <img src="${resource.image('search')}" alt=""/>
        </div>`;
const inputTpl =
        '<input class="l10n_ph-search l10n_al-search" type="text" name="search" autocomplete="off" value=""/>';
let inputIsVisible = false;
let prevPattern = '';
let searchVersion = 0;
let $search;
let $input;


const search = (pattern = '') => {
    if (pattern === prevPattern) {
        return;
    }
    prevPattern = pattern;
    searchVersion += 1;
    const version = searchVersion;

    if (!pattern) {
        $input.rmCls('pending');
        view.setLocation();
        return;
    }

    $input.addCls('pending');

    const href = location.getAbsHref();
    const number = Item.nextNumber();
    server.request({
        action: 'get',
        search: {
            href,
            pattern,
            ignorecase: settings.ignorecase
        }
    }).then(response => {
        if (version !== searchVersion || href !== location.getAbsHref()) {
            return;
        }
        $input.rmCls('pending');
        const {search: found, searchPart: isPart, err} = response || {};
        if (Array.isArray(found)) {
            view.setHint('noMatch');
            // the server stops after a while in very large folders
            view.setItems(Item.takeOver(found, number), isPart ? 'searchPart' : '');
            return;
        }
        // nobody knows whether there is a match
        view.setHint('');
        if (err === 'ERR_PATTERN') {
            view.setItems([], 'patternInvalid');
        } else {
            view.setItems([], 'loadFailed');
            prevPattern = null; // the next key tries it again
        }
    });
};

const update = () => {
    $search.find('img').attr('aria-expanded', inputIsVisible);
    if (inputIsVisible) {
        $search.addCls('active');
        $input.addCls('active');
        search(parsePattern($input.val(), settings.advanced));
    } else {
        search();
        $search.rmCls('active');
        $input.rmCls('active');
    }
};

const toggle = () => {
    inputIsVisible = !inputIsVisible;
    if (inputIsVisible) {
        event.pub('toolbar.opened', 'search');
    }
    update();
    if (inputIsVisible) {
        $input[0].focus();
    }
};

// Both replace the list, so only one of them is open. The text stays.
const onOpened = name => {
    if (name !== 'search' && inputIsVisible) {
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
        focus($search.find('img')[0]);
    }
};

const init = () => {
    if (!settings.enabled) {
        return;
    }

    $search = dom(tpl).appTo(base.$tools);
    $input = dom(inputTpl).appTo(base.$fields);

    asButton($search.find('img'), 'search').attr('aria-expanded', false).on('click', toggle);
    // a text can come without a key: pasted with the mouse, dictated, or
    // suggested by a phone
    const onInput = debounce(update, settings.debounceTime);
    $input.on('keydown', onKeydown).on('input', onInput).on('keyup', onInput);
    event.sub('location.changed', reset);
    event.sub('toolbar.opened', onOpened);
};


init();
