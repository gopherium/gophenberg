// SPDX-License-Identifier: Apache-2.0

declare module '@wordpress/block-library' {
	export interface CoreBlockModule {
		metadata: { name: string }
		init: () => void
	}
	export function __experimentalGetCoreBlocks(): CoreBlockModule[]
	export function registerCoreBlocks(blocks?: CoreBlockModule[]): void
}

declare module '@wordpress/block-editor' {
	import type { ComponentType, ReactNode } from 'react'

	export interface LayoutSizes {
		contentSize?: string
		wideSize?: string
	}
	export interface BlockListLayout extends LayoutSizes {
		type: string
	}
	export interface BlockEditorSettings {
		hasFixedToolbar?: boolean
		bodyPlaceholder?: string
		maxWidth?: number
		styles?: { css: string }[]
		__experimentalBlockPatterns?: unknown[]
		__experimentalFeatures?: {
			layout?: LayoutSizes
			useRootPaddingAwareAlignments?: boolean
			blocks?: Record<string, { dimensions?: { minHeight?: boolean } }>
		}
		__unstableIsBlockBasedTheme?: boolean
	}
	export const BlockEditorProvider: ComponentType<{
		value?: import('@wordpress/blocks').Block[]
		onInput?: (blocks: import('@wordpress/blocks').Block[]) => void
		onChange?: (blocks: import('@wordpress/blocks').Block[]) => void
		settings?: BlockEditorSettings
		useSubRegistry?: boolean
		children?: ReactNode
	}>
	export const BlockCanvas: ComponentType<{
		height?: string
		styles?: { css: string }[]
		children?: ReactNode
	}>
	export const BlockList: ComponentType<{ className?: string; layout?: BlockListLayout }>
	export const BlockBreadcrumb: ComponentType<{ rootLabelText?: string }>
	export const __experimentalListView: ComponentType<{ isExpanded?: boolean; focusOnMount?: boolean }>
	export const Inserter: ComponentType<{
		position?: string
		toggleProps?: { label?: string }
	}>
	export const BlockToolbar: ComponentType<{ hideDragHandle?: boolean }>
	export const BlockIcon: ComponentType<{ icon?: unknown }>
	export const NavigableToolbar: ComponentType<{
		'aria-label'?: string
		className?: string
		variant?: string
		focusEditorOnEscape?: boolean
		shouldUseKeyboardFocusShortcut?: boolean
		children?: ReactNode
	}>
	export const BlockInspector: ComponentType<Record<string, never>>
	export const WritingFlow: ComponentType<{ children?: ReactNode }>
	export const ObserveTyping: ComponentType<{ children?: ReactNode }>
}
