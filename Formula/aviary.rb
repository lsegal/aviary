# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.41'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.41/aviary_v1.0.41_darwin_arm64.tar.gz'
      sha256 'c5fa6025269f0286d19975cf83eb5f88c5ffe3f1a062aee05da0cf1a83180e31'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.41/aviary_v1.0.41_darwin_amd64.tar.gz'
      sha256 '29d662f1ce9e48f57fad5ea8dee42b21a3bf2e3a02797fc44b1b109a8a73eaa0'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.41/aviary_v1.0.41_linux_arm64.tar.gz'
      sha256 '653b5575e1c608db1b1a8ca291214c7d0bcab58b464c4223cffb014984604c2c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.41/aviary_v1.0.41_linux_amd64.tar.gz'
      sha256 '3a838d31c2db4ad1019f364e6ea2265ba06cd5a38e537d01fa920fdff1051096'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
