# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.367'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.367/aviary_v1.0.367_darwin_arm64.tar.gz'
      sha256 'fda8a1a4f4846a460130e6deff004f2bb6fc4574b0984f802637e98810fe4781'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.367/aviary_v1.0.367_darwin_amd64.tar.gz'
      sha256 '112b67106e5963ecb1cd0a7e64e0679c281fdb8c29c2a7e0ac93f105d0253445'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.367/aviary_v1.0.367_linux_arm64.tar.gz'
      sha256 'dc2d84ed4a333cd92f28786a2bef1d5b9cbee69a6e036e09df000c662b08709c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.367/aviary_v1.0.367_linux_amd64.tar.gz'
      sha256 'a5cc469d9d0179460cba3dc4819505b20122944fc34602490fa4c2d926b33c73'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
