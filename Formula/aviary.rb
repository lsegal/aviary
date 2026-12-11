# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.158'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.158/aviary_v1.0.158_darwin_arm64.tar.gz'
      sha256 'fa96cd25f54ae6c09559fd853d43a0cc282bd461ef6c3baadc1d582757da7cc2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.158/aviary_v1.0.158_darwin_amd64.tar.gz'
      sha256 'ca153cd30f9663f679afd142406d15344b12f47967771614d5a10051bcf6bc24'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.158/aviary_v1.0.158_linux_arm64.tar.gz'
      sha256 '1a036c37b15522b8839aceb3409c576b9d8c9c0e4fe039c15c20e3fb67a7a5e8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.158/aviary_v1.0.158_linux_amd64.tar.gz'
      sha256 '08fc3e12a60e77088a01bbdaa74df2a2277e734789b902ca5f77a54e9cb5139f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
