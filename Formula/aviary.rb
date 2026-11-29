# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.30'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.30/aviary_v1.0.30_darwin_arm64.tar.gz'
      sha256 '5997c45e44762de9ea88d85b23fab5b5bdf55803f4df1cc1eeee5155b0d2e50e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.30/aviary_v1.0.30_darwin_amd64.tar.gz'
      sha256 'ba1a3efe75e7bd0885c054e616031d6449b241fa76c14fbcd5c6d1a86bbea971'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.30/aviary_v1.0.30_linux_arm64.tar.gz'
      sha256 '8a2693ce006881034e6ff64310d4b974cb6679fc06c6869d379b46d884e52420'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.30/aviary_v1.0.30_linux_amd64.tar.gz'
      sha256 'd8d56d3ad395a43647338c0b6a5a9ea3b26fd94f066598de304082e0f90366a0'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
