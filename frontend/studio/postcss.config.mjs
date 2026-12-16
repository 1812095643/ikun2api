import tailwindcss from "@tailwindcss/postcss";
import contentTypography from "../config/contentTypography.mjs";

export default {
    plugins: [tailwindcss(), contentTypography],
};
