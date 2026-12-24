# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.293'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.293/aviary_v1.0.293_darwin_arm64.tar.gz'
      sha256 '5c922585b296b6406a8881d5147cbc6692ef917c454524cd9ff8fd1f2889db23'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.293/aviary_v1.0.293_darwin_amd64.tar.gz'
      sha256 '13e137da09367d234b10d6102d30f8cb2ac449b0c80caf1ff0fc0f4fce96531f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.293/aviary_v1.0.293_linux_arm64.tar.gz'
      sha256 '7a7201e1fe2d3ba4a5906e8cd7adb0469b095ec8f9263fe440a5b89cee9a1010'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.293/aviary_v1.0.293_linux_amd64.tar.gz'
      sha256 '6d30317f7fdbbd04698e6f55eedf2d540cf2a4114b958587a40e2975fa46a3ef'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
