import util from '../util/index.js';
import event from '../core/event.js';
import allsettings from '../core/settings.js';
const {map} = util;


const win = global.window;
const settings = Object.assign({
    enabled: false,
    proxy: false,
    id: 'G-0000000000' // GA4 measurement ID (format: G-XXXXXXXXXX)
}, allsettings['google-tag-id']);

const snippet = () => {
    // new gtag.js snippet for GA4
    const script = win.document.createElement('script');
    script.async = true;
    // passed on by the server, the script then sends its requests there, too
    script.src = settings.proxy ?
        allsettings.rootHref + '-/ga/' :
        `https://www.googletagmanager.com/gtag/js?id=${settings.id}`;
    win.document.head.appendChild(script);

    win.dataLayer = win.dataLayer || [];
    win.gtag = function gtag() {
        win.dataLayer.push(arguments);
    };
    win.gtag('js', new Date());
};

const init = () => {
    if (!settings.enabled) {
        return;
    }

    snippet();

    const domain = win.location.hostname;
    // GA4 configuration (for the available parameters, see
    // https://developers.google.com/analytics/devguides/collection/ga4/reference/config)
    win.gtag('config', settings.id, {
        send_page_view: false, // disable automatic page view events
        cookie_domain: domain, // set the cookie domain
        cookie_flags: 'SameSite=None; Secure' // set the cookie flags
    });

    event.sub('location.changed', item => {
        const loc = win.location;
        const pagePath = item.absHref;

        // send a GA4 page view event
        win.gtag('event', 'page_view', {
            page_title: map(item.getCrumb(), i => i.label).join(' > '),
            page_location: `${loc.protocol}//${loc.host}${pagePath}`,
            page_path: pagePath
        });
    });
};

init();
