# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.87'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.87/aviary_v1.0.87_darwin_arm64.tar.gz'
      sha256 '49d6745bd745427a78cc167fb4cf0e78d74c1b4f7f571809e092bd51bc4d6145'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.87/aviary_v1.0.87_darwin_amd64.tar.gz'
      sha256 'a78356aa0722af1e6cc707b49f0b7cd41dcc77138c6aeb9ec7b1c82d3c79c81e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.87/aviary_v1.0.87_linux_arm64.tar.gz'
      sha256 '6929d7b6467491552ed75aa105fe41cab3e0b252bfd2d0f8290deebfd215f8b2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.87/aviary_v1.0.87_linux_amd64.tar.gz'
      sha256 'c5babf2aec353ebc1e699203f8fe06cca8eb7f01d977fb3bffa2a1960b3227d9'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
