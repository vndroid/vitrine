import createDOMPurify from 'dompurify';


const purifier = createDOMPurify(global.window);

// Content of the files is not trusted. DOMPurify keeps some things by default
// that are dropped here: a style element restyles the whole page, a style
// attribute with a fixed position can cover it, an id or a name can shadow an
// element of the page that the script looks up by it, and a form could ask
// visitors for their password.
const usual = {
    FORBID_TAGS: ['style', 'form', 'button', 'select', 'option', 'optgroup', 'datalist', 'textarea', 'dialog'],
    FORBID_ATTR: ['id', 'name', 'style']
};
// Without everything that loads something, except for the "src" of images, audio
// and video files: the caller has to check it.
const inert = {
    ...usual,
    FORBID_TAGS: [...usual.FORBID_TAGS, 'svg', 'math', 'picture', 'track'],
    FORBID_ATTR: [...usual.FORBID_ATTR, 'background', 'poster', 'srcset'],
    RETURN_DOM_FRAGMENT: true
};

// the disabled checkboxes of task lists stay
purifier.addHook('uponSanitizeElement', (node, {tagName}) => {
    if (tagName === 'input' && !(node.type === 'checkbox' && node.disabled)) {
        node.remove();
    }
});

const sanitize_html = html => purifier.sanitize(html, usual);

// The nodes belong to a document without a page: their images are not loaded
// before the nodes are moved into the page.
const sanitize_nodes = html => purifier.sanitize(html, inert);

export default {
    sanitizeHtml: sanitize_html,
    sanitizeNodes: sanitize_nodes
};
