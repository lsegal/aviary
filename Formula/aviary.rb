# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.164'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.164/aviary_v1.0.164_darwin_arm64.tar.gz'
      sha256 'e5463087df41cb92a54469065565d709d46b60b10ae123a628cec9412eaf03ee'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.164/aviary_v1.0.164_darwin_amd64.tar.gz'
      sha256 '7dfe2a404c0b6e003d2834428cd3921b016c97439cf2cc26e06a08487f20d67f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.164/aviary_v1.0.164_linux_arm64.tar.gz'
      sha256 '9b775b3f6c6b6571250064c5eac84fe96277b092a90a39a7df9f2175be4197bb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.164/aviary_v1.0.164_linux_amd64.tar.gz'
      sha256 '9f39b1623fd7ef9052cae03e9c01fcb20db197d09eca69e300aaaca7f11e45ac'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
