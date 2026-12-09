import { AppShell as MantineAppShell, Burger, Group, NavLink, Text } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import { IconCalendar, IconLayoutBoard, IconUser } from '@tabler/icons-react';
import type { ReactNode } from 'react';
import { NavLink as RouterNavLink, Outlet, useLocation } from 'react-router';
import { useTranslation } from 'react-i18next';

import classes from './AppShell.module.css';

/** Frame of the signed-in area: header, navigation and the current page. */
export function AppShell() {
  const [opened, { toggle, close }] = useDisclosure(false);
  const { t } = useTranslation();

  return (
    <MantineAppShell
      header={{ height: 56 }}
      navbar={{ width: 220, breakpoint: 'sm', collapsed: { mobile: !opened } }}
      padding="md"
    >
      <MantineAppShell.Header className="safe-top">
        <Group h="100%" px="md" gap="sm" wrap="nowrap">
          <Burger opened={opened} onClick={toggle} hiddenFrom="sm" size="sm" aria-label={t('nav.menu')} />
          <Text fw={600} size="lg" className={classes.brand}>
            {t('app.name')}
          </Text>
        </Group>
      </MantineAppShell.Header>

      <MantineAppShell.Navbar className="safe-x">
        <MantineAppShell.Section grow p="sm">
          <NavItem to="/" icon={<IconLayoutBoard stroke={1.6} />} label={t('nav.boards')} onClick={close} />
          <NavItem to="/calendar" icon={<IconCalendar stroke={1.6} />} label={t('nav.calendar')} onClick={close} />
          <NavItem to="/profile" icon={<IconUser stroke={1.6} />} label={t('nav.profile')} onClick={close} />
        </MantineAppShell.Section>
      </MantineAppShell.Navbar>

      <MantineAppShell.Main>
        <Outlet />
      </MantineAppShell.Main>
    </MantineAppShell>
  );
}

type NavItemProps = {
  to: string;
  icon: ReactNode;
  label: string;
  onClick: () => void;
};

/** A navigation entry; "/" is active only for itself, the rest also for their sub-pages. */
function NavItem({ to, icon, label, onClick }: NavItemProps) {
  const { pathname } = useLocation();
  const active = to === '/' ? pathname === '/' : pathname === to || pathname.startsWith(`${to}/`);

  return (
    <NavLink
      component={RouterNavLink}
      to={to}
      label={label}
      leftSection={icon}
      active={active}
      onClick={onClick}
      variant="subtle"
      mb={4}
    />
  );
}
