import util from '../util/index.js';
const {dom, focus} = util;


const SEL_ROOT = 'body';
const TPL_SKIP = '<a id="skip" class="l10n-skipToContent" href="#content">skip to the content</a>';
// the tools are at the right end, and their input fields open to the left:
// no button moves when one is opened
const TPL_TOPBAR =
        `<div id="topbar" role="banner">
            <div id="toolbar"></div>
            <div id="flowbar"></div>
            <div id="fields"></div>
            <div id="tools"></div>
        </div>`;
const TPL_MAINROW =
        `<div id="mainrow">
            <div id="content" role="main" tabindex="-1"></div>
        </div>`;

const init = () => {
    const $root = dom(SEL_ROOT)
        .attr('id', 'root')
        .clr()
        .app(TPL_SKIP)
        .app(TPL_TOPBAR)
        .app(TPL_MAINROW);

    const $content = $root.find('#content');
    $root.find('#skip').on('click', ev => {
        ev.preventDefault(); // the address stays the one of the folder
        focus($content[0]);
    });

    return {
        $root,
        $topbar: $root.find('#topbar'),
        $toolbar: $root.find('#toolbar'),
        $flowbar: $root.find('#flowbar'),
        $fields: $root.find('#fields'),
        $tools: $root.find('#tools'),
        $mainrow: $root.find('#mainrow'),
        $content
    };
};

export default init();
