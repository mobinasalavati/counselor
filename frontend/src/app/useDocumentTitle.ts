import { useEffect } from 'react';

export const APP_NAME = 'دستیار مشاور کنکور';
export const STUDENT_APP_NAME = 'برنامهٔ مطالعهٔ من';

export function useDocumentTitle(title: string, appName: string = APP_NAME): void {
  useEffect(() => {
    document.title = `${title} | ${appName}`;
  }, [title, appName]);
}
