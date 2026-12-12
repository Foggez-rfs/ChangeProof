
const navigationItems = document.querySelectorAll(".nav-item");
const pageSections = document.querySelectorAll(".page-section");
const currentSection = document.getElementById("current-section");

const sectionNames = {
    dashboard: "Главная панель",
    servers: "Серверы",
    requests: "Запросы на изменения",
    sessions: "Рабочие сессии",
    verification: "Проверка изменений",
    audit: "Журнал действий",
    settings: "Настройки"
};

navigationItems.forEach((item) => {
    item.addEventListener("click", () => {
        const pageName = item.dataset.page;

        navigationItems.forEach((navItem) => {
            navItem.classList.remove("active");
        });

        pageSections.forEach((section) => {
            section.classList.remove("active");
        });

        item.classList.add("active");

        const selectedPage = document.getElementById(`page-${pageName}`);

        if (selectedPage) {
            selectedPage.classList.add("active");
        }

        currentSection.textContent = sectionNames[pageName] || "Раздел";
    });
});
