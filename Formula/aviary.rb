# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.342'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.342/aviary_v1.0.342_darwin_arm64.tar.gz'
      sha256 '81735c25c03de700e26a33270952788a06c7ae2162b7d3db2792689a7c9fc773'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.342/aviary_v1.0.342_darwin_amd64.tar.gz'
      sha256 '7121be6e9a086efad5b207d630037282ae64fcbb89a897a4cff8f213d65a1a43'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.342/aviary_v1.0.342_linux_arm64.tar.gz'
      sha256 '555df90b96c688e2c5b8ebdf2e14da871cc27517a8e89e59530c1f34ef0a3cf4'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.342/aviary_v1.0.342_linux_amd64.tar.gz'
      sha256 'b62544a5ec7e3691fb293de1faa5c9b1fc002d72c40e0af78da62f7950cbce37'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
