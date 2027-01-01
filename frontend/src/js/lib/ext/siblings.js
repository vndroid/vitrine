import util from '../util/index.js';
const {values} = util;


// Resolves to the files next to an item that the page may see. In search results
// only a part of them is known: the server is asked.
const getSiblings = async item => {
    const {parent} = item;
    if (!parent) {
        return [];
    }
    let items = values(parent.content);
    if (!parent.isCurrentFolder()) {
        items = (await parent.requestContent()).filter(other => other.parent === parent);
    }
    return items.filter(other => other !== item && !other.isFolder());
};


export default getSiblings;
