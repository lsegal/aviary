# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.68'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.68/aviary_v1.0.68_darwin_arm64.tar.gz'
      sha256 'c222caf98bbded11f84f9f343a225fa4951cd3ef32098ccfa153c013ae50d671'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.68/aviary_v1.0.68_darwin_amd64.tar.gz'
      sha256 '55984af71f7078a35ae94f5445767867e80cea5d5283e99ac51e2b89d18c251a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.68/aviary_v1.0.68_linux_arm64.tar.gz'
      sha256 '5143324e491b401034692925541784bb0cf60d0a291836a21925a9fd02f4da1c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.68/aviary_v1.0.68_linux_amd64.tar.gz'
      sha256 '070d07820b343b7d2b8c69d32c6cccada1e21814fc494b06950577e0f0ff7f9c'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
