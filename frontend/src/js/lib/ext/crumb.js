import util from '../util/index.js';
import event from '../core/event.js';
import location from '../core/location.js';
import resource from '../core/resource.js';
import allsettings from '../core/settings.js';
import base from '../view/base.js';
const {each, dom} = util;



const settings = Object.assign({
    enabled: false
}, allsettings.crumb);
const crumbbarTpl = '<div id="crumbbar" class="l10n_al-breadcrumb" role="navigation"></div>';
const crumbTpl =
        `<a class="crumb">
            <img class="sep" src="${resource.image('crumb')}" alt=""/>
            <span class="label"></span>
        </a>`;
const pageHintTpl =
        `<img class="hint" src="${resource.icon('folder-page')}" alt=""/>`;


const createHtml = item => {
    const $html = dom(crumbTpl);
    location.setLink($html, item);

    $html.find('.label').text(item.label);

    if (item.isCurrentFolder()) {
        $html.addCls('active').attr('aria-current', 'page');
    }

    if (!item.isManaged) {
        $html.app(dom(pageHintTpl));
    }

    item._$crumb = $html;
    $html[0]._item = item;
    $html[0]._isManaged = item.isManaged;

    return $html;
};

// folders that got a page of their own, or lost it
const update = () => {
    each(dom('#crumbbar').children(), el => {
        if (el._isManaged !== el._item.isManaged) {
            dom(el).rpl(createHtml(el._item));
        }
    });
};

const onLocationChanged = item => {
    const $crumb = item._$crumb;
    const $crumbbar = dom('#crumbbar');

    if ($crumb && $crumb.parent()[0] === $crumbbar[0]) {
        $crumbbar.children().rmCls('active').rmAttr('aria-current');
        $crumb.addCls('active').attr('aria-current', 'page');
    } else {
        $crumbbar.clr();
        each(item.getCrumb(), crumbItem => {
            $crumbbar.app(createHtml(crumbItem));
        });
    }
    update();
};

const init = () => {
    if (!settings.enabled) {
        return;
    }

    dom(crumbbarTpl).appTo(base.$flowbar);

    event.sub('location.changed', onLocationChanged);
    event.sub('location.refreshed', update);
};


init();
