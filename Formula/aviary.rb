# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.62'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.62/aviary_v1.0.62_darwin_arm64.tar.gz'
      sha256 'd986dd23d95e9fa54d9d09f6fd04a3dd9bf65d63e89afe59ef96b347ea47aefa'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.62/aviary_v1.0.62_darwin_amd64.tar.gz'
      sha256 '63bf605dd0b6527da0a76166e05613da48167196dcb4d36e797df629371543a8'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.62/aviary_v1.0.62_linux_arm64.tar.gz'
      sha256 '83722816a3b58712132c2296dae7b4a9bcd0b8589171058a9c34c67bbdf32d9b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.62/aviary_v1.0.62_linux_amd64.tar.gz'
      sha256 'eca98a4a2f5a4feef1e306f188be1dfc20c6638c2f83d1a9d7a419ff6c646b3b'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
