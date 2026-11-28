# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.22'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.22/aviary_v1.0.22_darwin_arm64.tar.gz'
      sha256 'd61e31c940598f894e75ee726fea3c43bbe9cec06ea34edf5d7ad9dfe597a594'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.22/aviary_v1.0.22_darwin_amd64.tar.gz'
      sha256 'a1e641c552031f0c8276c5c7823e69a906d91d6c56a3e1f2d34eb6a0ef3346f7'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.22/aviary_v1.0.22_linux_arm64.tar.gz'
      sha256 'f7cabbbad7640c06f021d50dd5fe45b160a0086f17c1c9907f425a1e54c9a0e6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.22/aviary_v1.0.22_linux_amd64.tar.gz'
      sha256 'f82f94e2e82aeb99017dedd01c4e82f46343273769b59836e99bd0cc26ce7143'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
