const fs = require('fs');

const data = JSON.parse(fs.readFileSync("/usr/local/google/home/elhadik/.gemini/jetski/brain/78bacefe-2d4b-470b-91d3-19e7b044208d/.system_generated/tasks/task-328.log", 'utf8'));
const a2ui = data.a2ui;

try {
    const cleanStr = a2ui.replace(/<a2ui-json>|<\/a2ui-json>/g, '').trim();
    const a2uiArray = JSON.parse(cleanStr);
    console.log("JSON parsed successfully in JS Node!");
} catch (e) {
    console.error("JS Node JSON.parse failed:", e);
}
